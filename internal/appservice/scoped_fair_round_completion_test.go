package appservice

import (
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedFairRoundActualRemainingCandidateCompletesAndPreservesOriginalRates(t *testing.T) {
	f := newScopedFairRoundFixture(t, nil)
	base := f.query.Candidates[0].Identity
	scopedChainThreeForTest(t, f.learner, f.lease, f.query, f.clock, "rates-base-", base, nil, f.chains[base], 64<<10)
	health, _ := f.learner.Read(f.lease, f.query, f.clock.Load())
	first := health.Trial
	budget := f.budget(t, first)
	firstID := first.Metadata().CandidateIdentity
	for i := 0; i < 3; i++ {
		budget.used, budget.active, budget.remaining = uint32(i+1), 1, uint32(2-i)
		flow := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock, "rates-first-"+string(rune('a'+i)), firstID, first, f.chains[firstID])
		for sequence := int64(1); sequence <= 3; sequence++ {
			scopedTransferWindow(t, f.learner, flow, f.clock, sequence, time.Second, 12_000_000)
		}
		budget.active = 0
		if i == 2 {
			scopedTransferWindow(t, f.learner, flow, f.clock, 4, time.Second, 12_000_000)
		}
	}
	entry := f.entry(t)
	if entry.trial == first || len(entry.transfer.CompletedRounds) != 1 {
		t.Fatal("actual first alternative blocked the remaining finite candidate")
	}
	firstHistory := cloneScopedTransferState(entry.transfer).CompletedRounds
	second := entry.trial
	secondID := second.Metadata().CandidateIdentity
	if second.Metadata().BaselineIdentity != firstID {
		t.Fatal("canonical improvement was not retained as the incumbent", second.Metadata())
	}
	secondBudget := f.budget(t, second)
	for i := 0; i < 3; i++ {
		secondBudget.used, secondBudget.active, secondBudget.remaining = uint32(i+1), 1, uint32(2-i)
		flow := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock, "rates-second-"+string(rune('a'+i)), secondID, second, f.chains[secondID])
		for sequence := int64(1); sequence <= 3; sequence++ {
			scopedTransferWindow(t, f.learner, flow, f.clock, sequence, time.Second, 52_000_000)
		}
		secondBudget.active = 0
	}
	health, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || health.TransferComparison == nil || health.TransferComparison.CandidateLowerBPS != 52_000_000 ||
		health.TransferComparison.BaselineUpperBPS != 12_000_000 || health.Trial != nil || !reflect.DeepEqual(firstHistory, f.entry(t).transfer.CompletedRounds) {
		t.Fatal("second finite round lost genuine original rates/termination/immutable old six", health)
	}
	prepared, err := routing.PrepareScopedNativeRank(f.learner.private.profile, f.learner.private.generation, f.learner.private.collection.Planning().Behavior, f.query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	match, _ := routing.RoutePlanTargetMatchKey(f.query.Target.Identity)
	ranked, err := prepared.Rank(routing.ScopedNativeRankInput{NowUnixMS: f.clock.Load(), ValidUntilUnixMS: f.lease.Binding().ValidUntilUnixMS, Network: f.learner.private.network,
		MatchKey: match, Health: health.Health, HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS, TransferComparison: health.TransferComparison})
	if err != nil || ranked.OrderedCandidateIdentities[0] != secondID {
		t.Fatal("one canonical Rank did not choose the independently faster second candidate", ranked, err)
	}
	row := scopedTransferReadForTest(t, f.svc, f.lease, f.clock.Load())
	if row.Transfer.ComparisonIdentitySHA256 != health.ComparisonIdentitySHA256 || len(row.Transfer.Paths) != 3 {
		t.Fatal("current public evidence lost completed paths or disagreed with Rank")
	}
}
