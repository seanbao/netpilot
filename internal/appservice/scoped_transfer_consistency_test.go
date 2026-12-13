package appservice

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Replay the reducer and Rank with a latency leader that wins twice before
// losing on typical transfer rate. These synthetic samples grant no trial.
func TestScopedTransferConsistencyKeepsOnlyTheWinningRound(t *testing.T) {
	svc, learner, _, query, _, clock := enhancementLearningFixture(t)
	t.Cleanup(func() { _ = svc.Close() })
	p := learner.private
	var candidates []routing.ScopedNativeRankCandidate
	var paths []routing.BoundPathRef
	for _, id := range []string{"peak", "slow-1", "slow-2", "consistent", "slow-3"} {
		candidate := routing.ScopedNativeRankCandidate{Identity: id, Direction: "proxy"}
		path, err := routing.ScopedNativeCandidatePath(p.profile, p.generation, candidate)
		if err != nil {
			t.Fatal(err)
		}
		candidates = append(candidates, candidate)
		paths = append(paths, path)
	}
	ranker, err := routing.PrepareScopedNativeTLSHelloRank(p.profile, p.generation, p.collection.Planning().Behavior, candidates)
	if err != nil {
		t.Fatal(err)
	}
	start := clock.Load()
	state := &runtimeScopedTransferState{ExplorationSchemaVersion: 2, ExplorationUntilUnixMS: start + 180_000}
	samples := func(index int, marker string, rates [3]int64) []runtimeTransferSample {
		var result []runtimeTransferSample
		for _, rate := range rates {
			end := clock.Add(3_100)
			result = append(result, runtimeTransferSample{
				Path: paths[index], AdapterChain: []string{candidates[index].Identity}, DestinationIsFakeIP: true,
				StreamSHA256: fmt.Sprintf("sha256:%064x", end), TrialIdentitySHA256: marker,
				StartedUnixNS: (end - 3_000) * 1_000_000, ObservedUnixNS: end * 1_000_000,
				ElapsedNS: int64(3 * time.Second), DownloadBytes: 3 * rate, Windows: 3,
			})
		}
		return result
	}
	baseline := samples(0, "", [3]int64{9_364_000, 884_773, 2_617_000})
	check := func(now int64, winner int, until int64) {
		t.Helper()
		_, c := scopedTransferSelectedComparison(state, now)
		if c == nil {
			t.Fatal("lost the complete comparison")
		}
		input := routing.ScopedNativeRankInput{Network: p.network, MatchKey: c.MatchKey, TransferComparison: c,
			NowUnixMS: now, ValidUntilUnixMS: now + 2_000, HealthObservedAtUnixMS: now - 1}
		for i, candidate := range candidates {
			latency := uint32(2 + i*50)
			input.Health = append(input.Health, routing.ScopedNativeRankHealth{Identity: candidate.Identity, Health: routing.PathHealth{
				ContextID: p.network.OpaqueID, State: routing.PathHealthHealthy, AvailabilityConfidenceBPS: 9000,
				ConnectLatencyP50MS: latency, ConnectLatencyP95MS: latency, EvidenceCount: 10, LastObservedUnixMS: now - 1,
			}})
		}
		ranked, err := ranker.Rank(input)
		if err != nil || ranked.Plan.Primary != paths[winner] {
			t.Fatal("unexpected incumbent", ranked.OrderedCandidateIdentities, err)
		}
		if until > 0 && (ranked.Plan.ReasonCode != routing.RoutePlanReasonTransferConsistency || ranked.Plan.ValidUntilUnixMS > until) {
			t.Fatal("lost or renewed the original one-minute preference")
		}
	}
	var deadline int64
	for i := 1; i < len(paths); i++ {
		rates := [3]int64{90_000, 128_000, 65_000}
		if i == 3 {
			rates = [3]int64{5_568_000, 5_920_000, 4_032_000}
		}
		trial := &routing.RouteTransferTrial{Candidate: paths[i], IdentitySHA256: fmt.Sprintf("sha256:%064x", i),
			IssuedAtUnixMS: clock.Load(), ValidUntilUnixMS: clock.Load() + defaultTransferTrialTTLMS}
		challenger := samples(i, trial.IdentitySHA256, rates)
		state.Decision = runtimeTransferDecision{
			Binding:       routing.RouteObservedBinding{OriginalPath: paths[0], TargetIdentity: query.Target.Identity},
			CreatedUnixMS: start, ValidUntilUnixMS: start + defaultTransferDecisionTTLMS, Trial: trial,
			Baseline: &baseline[0].Path, BaselineTrialIdentitySHA256: baseline[0].TrialIdentitySHA256,
			Samples: append(slices.Clone(baseline), challenger...),
		}
		if i == 3 {
			baseline, deadline = challenger, clock.Load()+60_000
		}
		check(clock.Load(), slices.Index(paths, baseline[0].Path), deadline)
		if i < len(paths)-1 {
			state.CompletedRounds = append(state.CompletedRounds, runtimeScopedTransferCompletedRound{Decision: state.Decision})
		}
	}
	check(deadline-1, 3, deadline)
	check(deadline, 0, 0)
	// An identical rate from a replacement stream cannot inherit the old win.
	state.Decision.Samples[0].StreamSHA256 = fmt.Sprintf("sha256:%064x", 99)
	check(deadline-1, 0, 0)
}
