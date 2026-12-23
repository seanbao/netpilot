package appservice

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Core trusted-port controls. Actual Native monotonic I/O origin is separately
// tested with real sockets; these objects cannot prove that layer.
type responseStartTestWitness struct {
	*enhancementLearningTestWitness
	timing RuntimeEnhancementResponseStartTiming
	valid  bool
	ticket *RuntimeEnhancementTargetSelectionTicket
}

func (w *responseStartTestWitness) TargetTCPSelectionTicket() *RuntimeEnhancementTargetSelectionTicket {
	return w.ticket
}

func (w *responseStartTestWitness) ResponseStartTiming() (RuntimeEnhancementResponseStartTiming, bool) {
	return w.timing, w.valid
}

func responseStartFirstFacts(flow *RuntimeEnhancementTargetFlow, elapsed time.Duration) RuntimeEnhancementTargetOutcome {
	facts := cloneScopedTransferFacts(flow.private.facts)
	facts.Flow = flow
	facts.Kind = "transport_progress"
	facts.ObservedUnixNS = facts.StartedUnixNS + int64(elapsed)
	facts.ObservedAtUnixMS = facts.ObservedUnixNS / 1_000_000
	facts.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, StartedUnixNS: facts.StartedUnixNS, ObservedUnixNS: facts.ObservedUnixNS, ElapsedNS: int64(elapsed), UploadEndBytes: 100, DownloadEndBytes: 25}}
	return facts
}

func TestScopedResponseStartThreeOriginalIOReceiptsRankWithoutFabricatingConnectOrACK(t *testing.T) {
	svc, learner, lease, query, reader, clock := enhancementLearningFixture(t)
	query.OriginalCandidateIdentity = query.Candidates[0].Identity
	for index, ms := range []int64{160, 42} {
		chain := scopedChainCustodyForTest(query.Candidates[index].Identity, 1)
		for attempt := 0; attempt < 3; attempt++ {
			flow := scopedChainOpenedForTest(t, learner, lease, query, clock, fmt.Sprintf("response-%d-%d", index, attempt), query.Candidates[index].Identity, nil, chain)
			facts := responseStartFirstFacts(flow, time.Duration(ms)*time.Millisecond)
			clock.Store(facts.ObservedAtUnixMS)
			w := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, valid: true,
				timing: RuntimeEnhancementResponseStartTiming{AttemptID: facts.AttemptID, CandidateIdentity: facts.CandidateIdentity, StartedAtUnixMS: flow.private.facts.ObservedAtUnixMS, FinishedAtUnixMS: facts.ObservedAtUnixMS, Elapsed: time.Duration(ms) * time.Millisecond}}
			if result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || result.Accepted != 1 {
				t.Fatal(result, err)
			}
		}
	}
	health, ok := learner.Read(lease, query, clock.Load())
	if !ok || len(health.Health) != 2 {
		t.Fatal("actual independent two-way availability missing", health)
	}
	for _, row := range health.Health {
		want := uint32(160)
		if row.Identity == query.Candidates[1].Identity {
			want = 42
		}
		if row.Health.ResponseStartSampleCount != 3 || row.Health.ResponseStartWaitingP50MS != want || row.Health.ConnectLatencyP50MS != 0 || row.Health.ProxySetupLatencyP50MS != 0 {
			t.Fatal("response-start waiting masqueraded as target-connect/ACK", row)
		}
	}
	prepared, err := routing.PrepareScopedNativeRank(learner.private.profile, learner.private.generation, learner.private.collection.Planning().Behavior, query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	match, _ := routing.RoutePlanTargetMatchKey(query.Target.Identity)
	ranked, err := prepared.Rank(routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: learner.private.network, MatchKey: match,
		Health: health.Health, HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS})
	if err != nil || ranked.OrderedCandidateIdentities[0] != query.Candidates[1].Identity {
		t.Fatal("same measured phase did not reach the one canonical Rank", ranked, err)
	}
	oldLease, oldBinding, originalHealth := lease, lease.Binding(), health
	clock.Store(oldBinding.ValidUntilUnixMS - 1_000)
	learner, lease = reissuePassiveLearningCaptureForTest(t, svc, oldBinding.ProfileID, reader, clock)
	clock.Store(oldBinding.ValidUntilUnixMS + 1_000)
	health, ok = learner.Read(lease, query, clock.Load())
	if !ok || oldLease.Current() || !lease.Current() || !reflect.DeepEqual(oldBinding, oldLease.Binding()) ||
		health.ValidUntilUnixMS != originalHealth.ValidUntilUnixMS || !reflect.DeepEqual(health.Health, originalHealth.Health) {
		t.Fatal("current new cohort lost or renewed the original first-down receipts", health)
	}
	before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	version := svc.stateStore().versionLocked()
	row := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if len(row.ResponseStartPriors) != 2 {
		t.Fatal("public candidate receipts absent", row.ResponseStartPriors)
	}
	for _, prior := range row.ResponseStartPriors {
		if prior.SourceCurrent != nil || prior.EligibleForRank != nil || prior.MeasurementKind != "dial_to_first_down" || prior.State != "observed_only" {
			t.Fatal("unknown source invented current eligibility", prior)
		}
	}
	row.ResponseStartPriors[0].WaitingP50MS = 999
	again := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if again.ResponseStartPriors[0].WaitingP50MS == 999 || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) || version != svc.stateStore().versionLocked() {
		t.Fatal("read aliases/renews/persists private response facts")
	}
	inert := newRuntimeEnhancementTargetLearningStore(before)
	for _, entry := range inert.view.Load().entries {
		if len(entry.responseStarts) != 0 {
			t.Fatal("stored DTO restored private I/O custody")
		}
	}
}

func TestScopedResponseStartInvalidPhaseTupleOrMissingPositiveIOCannotMintPrior(t *testing.T) {
	for _, bad := range []string{"phase", "attempt", "candidate", "future", "elapsed", "up", "down", "chain"} {
		t.Run(bad, func(t *testing.T) {
			_, learner, lease, query, _, clock := enhancementLearningFixture(t)
			chain := scopedChainCustodyForTest(query.Candidates[0].Identity, 1)
			flow := scopedChainOpenedForTest(t, learner, lease, query, clock, "response-negative", query.Candidates[0].Identity, nil, chain)
			facts := responseStartFirstFacts(flow, 42*time.Millisecond)
			clock.Store(facts.ObservedAtUnixMS)
			w := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, valid: true,
				timing: RuntimeEnhancementResponseStartTiming{AttemptID: facts.AttemptID, CandidateIdentity: facts.CandidateIdentity, StartedAtUnixMS: flow.private.facts.ObservedAtUnixMS, FinishedAtUnixMS: facts.ObservedAtUnixMS, Elapsed: 42 * time.Millisecond}}
			switch bad {
			case "phase":
				w.facts.Kind = "adapter_return"
			case "attempt":
				w.timing.AttemptID = "foreign"
			case "candidate":
				w.timing.CandidateIdentity = query.Candidates[1].Identity
			case "future":
				w.timing.FinishedAtUnixMS++
			case "elapsed":
				w.timing.Elapsed = 121 * time.Second
			case "up":
				w.facts.Windows[0].UploadEndBytes = 0
			case "down":
				w.facts.Windows[0].DownloadEndBytes = 0
			case "chain":
				chain.current.Store(false)
			}
			if _, valid := scopedResponseStartTiming(w, w.facts); valid {
				t.Fatal("invalid optional I/O source accepted", bad)
			}
		})
	}
}

func TestScopedShortExchangeClosedSamplesCorrectEarlyTLSOrdering(t *testing.T) {
	svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
	query.OriginalCandidateIdentity = query.Candidates[0].Identity
	for i, phases := range [][2]int64{{8, 176}, {78, 92}} {
		id := query.Candidates[i].Identity
		chain := scopedChainCustodyForTest(id, 1)
		for a := 0; a < 3; a++ {
			flow := scopedChainOpenedForTest(t, learner, lease, query, clock, fmt.Sprintf("later-%d-%d", i, a), id, nil, chain)
			duration := time.Duration(phases[1]) * time.Millisecond
			facts := scopedTerminalFacts(flow, duration)
			clock.Store(facts.ObservedAtUnixMS)
			raw := flow.private.facts.ObservedAtUnixMS
			w := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts},
				timing: RuntimeEnhancementResponseStartTiming{AttemptID: facts.AttemptID, CandidateIdentity: id, StartedAtUnixMS: raw, FinishedAtUnixMS: raw + phases[0], Elapsed: time.Duration(phases[0]) * time.Millisecond, ShortExchangeElapsed: duration}, valid: true}
			if r, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || r.Accepted != 1 {
				t.Fatal(err, r)
			}
		}
	}
	health, ok := learner.Read(lease, query, clock.Load())
	if !ok {
		t.Fatal("missing target health")
	}
	for _, row := range health.Health {
		if row.Health.ShortExchangeSampleCount != 3 || row.Health.ResponseStartSampleCount != 3 {
			t.Fatal(row.Health)
		}
	}
	rank, err := routing.PrepareScopedNativeRank(learner.private.profile, learner.private.generation, learner.private.collection.Planning().Behavior, query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := routing.RoutePlanTargetMatchKey(query.Target.Identity)
	r, err := rank.Rank(routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: learner.private.network, MatchKey: m, Health: health.Health, HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS})
	if err != nil || r.OrderedCandidateIdentities[0] != query.Candidates[1].Identity {
		t.Fatal("later comparable phase did not reach production rank", r, err)
	}
	d := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if len(d.ResponseStartPriors) != 4 {
		t.Fatal("both phases per candidate required", d.ResponseStartPriors)
	}
	for _, q := range d.ResponseStartPriors {
		if q.SampleCount != 3 || q.MeasurementKind == "short_exchange_waiting" && q.WaitingP50MS != 92 && q.WaitingP50MS != 176 {
			t.Fatal(q)
		}
	}
}
