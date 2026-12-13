package appservice

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedFairSixCandidatesAcrossSourceRenewal(t *testing.T) {
	for _, tc := range []struct {
		name        string
		dnsTTL      time.Duration
		expireFirst bool
		variable    bool
	}{{name: "original_decision"}, {name: "original_dns", dnsTTL: 95 * time.Second}, {name: "slow_first_challenger", expireFirst: true}, {name: "one_peak_then_consistent_challenger", variable: true}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newScopedFairRoundFixture(t, nil)
			for _, name := range []string{"fourth", "fifth", "sixth"} {
				candidate := routing.ScopedNativeRankCandidate{Identity: "actual-root/actual-" + name, Direction: "proxy"}
				f.query.Candidates = append(f.query.Candidates, candidate)
				f.chains[candidate.Identity] = scopedChainCustodyForTest(candidate.Identity, 1)
			}
			start := f.clock.Load()
			if tc.dnsTTL > 0 {
				f.query.Target.DNSValidUntilUnixMS = start + tc.dnsTTL.Milliseconds()
			}
			clock := func() time.Time { return time.UnixMilli(f.clock.Load()) }
			original := f.lease.Binding()
			prior := enhancementCollectionRequest(t, f.svc, original.ProfileID)
			renewals := 0
			// Refresh the admitted reader and obtain a new collection through the same
			// Core entry points as the mobile owner, substituting only its clock.
			renewIfDue := func() {
				t.Helper()
				binding := f.learner.private.collection.Binding()
				now := f.clock.Load()
				if binding.ValidUntilUnixMS-now > 6000 {
					return
				}
				if now >= binding.ValidUntilUnixMS {
					t.Fatal("missed source renewal")
				}
				fresh := cloneEnhancementReviewCapture(f.reader.graph)
				fresh.CaptureID = fmt.Sprintf("%032x", renewals+1)
				fresh.IssuedAtUnixMS = now
				fresh.ValidUntilUnixMS = now + 30_000
				f.reader.fresh = fresh
				if err := f.svc.refreshRuntimeScopedExecutionMetadata(t.Context(), binding.ProfileID, binding.CatalogCaptureID, binding.Publication, clock); err != nil {
					t.Fatal("refresh admitted graph", err)
				}
				next, err := f.svc.readRuntimeScopedEnhancementRenewalPlans(t.Context(), binding, prior, clock)
				if err != nil {
					t.Fatal("renew retained plans", err)
				}
				collection, err := f.svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), next, clock)
				if err != nil || len(collection.Leases()) != 1 {
					t.Fatal("renew collection", err)
				}
				learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
				if err != nil {
					t.Fatal(err)
				}
				lease := collection.Leases()[0]
				b := lease.Binding()
				if b.RecordSHA256 != original.RecordSHA256 || b.ScopeSHA256 != original.ScopeSHA256 || b.Publication != original.Publication || b.ValidUntilUnixMS <= binding.ValidUntilUnixMS || b.ValidUntilUnixMS > now+30_000 || f.lease.Current() {
					t.Fatal("renewal changed authorization or left old lease executable")
				}
				f.learner, f.lease, prior = learner, lease, next
				renewals++
			}
			baseline := f.query.OriginalCandidateIdentity
			scopedChainThreeForTest(t, f.learner, f.lease, f.query, f.clock, "six-baseline-", baseline, nil, f.chains[baseline], 64<<10)
			initial := cloneScopedTransferState(f.entry(t).transfer)
			explorationDeadline := initial.Decision.CreatedUnixMS + defaultTransferDecisionTTLMS
			if tc.dnsTTL > 0 {
				explorationDeadline = min(explorationDeadline, f.query.Target.DNSValidUntilUnixMS)
			}
			if initial.ExplorationUntilUnixMS != explorationDeadline {
				t.Fatal("original exploration deadline", initial.ExplorationUntilUnixMS, explorationDeadline)
			}
			seen := map[string]bool{baseline: true}
			var archived []runtimeScopedTransferCompletedRound
			var firstDeadline int64
			var fastestCandidate string
			var lastIssued int64
			for round := 1; round < len(f.query.Candidates); round++ {
				renewIfDue()
				health, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
				if !ok || health.Trial == nil {
					t.Fatalf("no current trial at candidate %d after %d source renewals", round, renewals)
				}
				trial := health.Trial
				meta := trial.Metadata()
				candidate := meta.CandidateIdentity
				if seen[candidate] || f.chains[candidate] == nil || meta.ValidUntilUnixMS != min(meta.IssuedAtUnixMS+defaultTransferTrialTTLMS, explorationDeadline) {
					t.Fatal("reused candidate or incorrect trial deadline", round, meta)
				}
				seen[candidate] = true
				lastIssued = meta.IssuedAtUnixMS
				windowBytes := int64(128 << 10)
				if round == 1 {
					firstDeadline = meta.ValidUntilUnixMS
				}
				if round == 1 && !tc.expireFirst || round == 2 && tc.expireFirst {
					fastestCandidate = candidate
					windowBytes = 8 << 20
				}
				budget := f.budget(t, trial)
				if tc.expireFirst && round == 1 {
					budget.used, budget.active, budget.remaining = 1, 1, 2
					slow := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock, "unfinished-download", candidate, trial, f.chains[candidate])
					for seq := int64(1); seq <= 3; seq++ {
						scopedTransferWindow(t, f.learner, slow, f.clock, seq, time.Second, 64<<10)
					}
					for f.clock.Load() < meta.ValidUntilUnixMS {
						f.clock.Add(min(1000, meta.ValidUntilUnixMS-f.clock.Load()))
						renewIfDue()
					}
					rebased := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock, "later-baseline", baseline, nil, f.chains[baseline])
					budget.remaining = 0
					scopedTransferWindow(t, f.learner, rebased, f.clock, 1, time.Second, 64<<10)
					budget.active, budget.unknown = 0, true
					scopedTransferWindow(t, f.learner, rebased, f.clock, 2, time.Second, 64<<10)
					if f.entry(t).trial != trial || trial.Current() {
						t.Fatal("active or unknown expired account permitted another trial")
					}
					budget.unknown = false
					scopedTransferWindow(t, f.learner, rebased, f.clock, 3, time.Second, 64<<10)
					settled := f.entry(t)
					if len(settled.transfer.CompletedRounds) != 1 || !settled.transfer.CompletedRounds[0].ExpiredIncomplete ||
						settled.trial == trial || settled.trial == nil || settled.trial.Metadata().BaselineIdentity != baseline {
						t.Fatal("an inactive incomplete challenger blocked the next path or displaced the baseline")
					}
					archived = cloneScopedTransferState(settled.transfer).CompletedRounds
					continue
				}
				for i := 0; i < 3; i++ {
					renewIfDue()
					if tc.variable {
						// Same ordering and ratio as the phone's three sustained
						// observations per path. The original incumbent peaks once.
						switch round {
						case 1:
							windowBytes = [3]int64{2617000, 9364000, 884773}[i]
						case 2:
							fastestCandidate = candidate
							windowBytes = [3]int64{5920000, 5568000, 4032000}[i]
						}
					}
					budget.used, budget.active, budget.remaining = uint32(i+1), 1, uint32(2-i)
					flow := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock, fmt.Sprintf("six-%d-%d", round, i), candidate, trial, f.chains[candidate])
					for seq := int64(1); seq <= 3; seq++ {
						scopedTransferWindow(t, f.learner, flow, f.clock, seq, 1700*time.Millisecond, windowBytes)
					}
					budget.active = 0
					if i == 2 && round < len(f.query.Candidates)-1 {
						scopedTransferWindow(t, f.learner, flow, f.clock, 4, 250*time.Millisecond, 64<<10)
					}
				}
				current := f.entry(t).transfer
				if current.ExplorationUntilUnixMS != explorationDeadline || current.Decision.CreatedUnixMS != initial.Decision.CreatedUnixMS || current.Decision.ValidUntilUnixMS != initial.Decision.ValidUntilUnixMS {
					t.Fatal("a row or source renewal extended the original decision")
				}
				if len(current.CompletedRounds) != min(round, len(f.query.Candidates)-2) {
					t.Fatalf("unexpected settled rounds after candidate %d: %d", round, len(current.CompletedRounds))
				}
				for i := range archived {
					if !reflect.DeepEqual(archived[i], current.CompletedRounds[i]) {
						t.Fatal("settled earlier round was rewritten", i)
					}
				}
				archived = cloneScopedTransferState(current).CompletedRounds
			}
			health, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
			if !ok || health.Trial != nil || health.TransferComparison == nil || health.TransferComparison.BaselineLowerBPS <= health.TransferComparison.CandidateUpperBPS || len(seen) != 6 || len(archived) != 4 || renewals < 2 || lastIssued <= firstDeadline {
				t.Fatalf("final six candidates comparison: seen=%d history=%d renewals=%d elapsed=%d preferred=%s health=%+v", len(seen), len(archived), renewals, f.clock.Load()-start, fastestCandidate, health)
			}
			row := scopedTransferReadForTest(t, f.svc, f.lease, f.clock.Load())
			if row.Transfer == nil || len(row.Transfer.Paths) != 6 || row.Transfer.Trial == nil || row.Transfer.Trial.BaselineIdentity != fastestCandidate {
				t.Fatal("completed six-candidate report lost original fastest incumbent")
			}

		})
	}
}
