package appservice

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// An otherwise fast, previously established path timed out once. Keep
// the failure in both the live ledger and the ranking snapshot throughout.
func timeoutReviewFixture(t *testing.T) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome, []routing.ScopedNativeRankHealth) {
	t.Helper()
	p, e, f, x := pacedResponseFixture(t, 32_000)
	now := x.ObservedAtUnixMS
	e.responseStarts = e.responseStarts[1:]
	e.paths = []routing.BoundPathRef{{Name: "US"}, {Name: "HK"}, {Name: "DIRECT"}}
	at := now - 80_000
	key := routing.TargetEvidenceKey{Target: x.Query.Target.Identity, Path: e.paths[2], Level: routing.TargetEvidenceDial}
	failure := routing.TargetObservation{RequestID: "timeout", AttemptID: "timeout", Key: key, Outcome: routing.TargetEvidenceFailure, FailureCode: "dial_timeout", StartedAtUnixMS: at - 2000, ObservedAtUnixMS: at, ValidUntilUnixMS: at + 300_000}
	e.snapshot.Records = []routing.TargetEvidenceRecord{{Key: key, Summary: routing.TargetEvidenceSummary{State: routing.TargetEvidenceDegraded, FailureCount: 1, ConsecutiveFailures: 1, LastObservedUnixMS: at, ValidUntilUnixMS: failure.ValidUntilUnixMS}, Events: []routing.TargetObservation{failure}}}
	key.Level = routing.TargetEvidenceBidirectional
	answered := routing.TargetEvidenceRecord{Key: key, Summary: routing.TargetEvidenceSummary{State: routing.TargetEvidenceAvailable, SuccessCount: 3, LastObservedUnixMS: at - 25_000, ValidUntilUnixMS: now + 100_000}}
	peerChain, _ := scopedNativeChainCapture(scopedChainCustodyForTest("DIRECT", 1))
	for i := range 3 {
		s := runtimeScopedResponseStart{AttemptID: fmt.Sprintf("fast-%d", i), CandidateIdentity: "DIRECT", StartedAtUnixMS: at - int64(3-i)*25_000 - 60, ElapsedMS: 60, chain: peerChain}
		s.ObservedAtUnixMS = s.StartedAtUnixMS + 60
		s.ValidUntilUnixMS = s.ObservedAtUnixMS + defaultTransferDecisionTTLMS
		answered.Events = append(answered.Events, routing.TargetObservation{RequestID: s.AttemptID, AttemptID: s.AttemptID + ":1", Key: key, StartedAtUnixMS: s.StartedAtUnixMS, ObservedAtUnixMS: s.ObservedAtUnixMS, ValidUntilUnixMS: s.ValidUntilUnixMS, Outcome: routing.TargetEvidenceSuccess})
		e.responseStarts = append(e.responseStarts, s)
	}
	e.snapshot.Records = append(e.snapshot.Records, answered)
	health := []routing.ScopedNativeRankHealth{
		{Identity: "DIRECT", Health: routing.PathHealth{State: routing.PathHealthDegraded, ContextID: p.network.OpaqueID, ConsecutiveFailures: 1, LastObservedUnixMS: at}},
		{Identity: "US", Health: routing.PathHealth{State: routing.PathHealthHealthy, ContextID: p.network.OpaqueID, EvidenceCount: 5, AvailabilityConfidenceBPS: 8500, ResponseStartSampleCount: 4, ResponseStartWaitingP50MS: 540, LastObservedUnixMS: now}},
	}
	return p, e, f, x, health
}

func TestTimeoutReviewRequiresAnIsolatedMissAndTwoLiveHistories(t *testing.T) {
	for _, mode := range []string{"admit", "unconfirmed", "refusal", "still cooling", "other target", "missing peer", "single peer", "burst", "no gain", "other phase", "wrong producer", "wrong start", "window alias", "repeated body", "changed peer", "before timeout", "already reviewed", "spent coverage", "permission", "restored", "two failures", "dns", "newer failure", "debit"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x, _ := timeoutReviewFixture(t)
			now := x.ObservedAtUnixMS
			failed := &e.snapshot.Records[0]
			switch mode {
			case "unconfirmed":
				failed.Events[0].Outcome = routing.TargetEvidenceUnknown
			case "refusal":
				failed.Events[0].FailureCode = "dial_refused"
			case "still cooling":
				failed.Summary.State = routing.TargetEvidenceCooling
				failed.Summary.CooldownUntilUnixMS = now + 5000
			case "other target":
				failed.Key.Target.Port++
			case "missing peer":
				e.snapshot.Records = e.snapshot.Records[:1]
			case "single peer":
				e.responseStarts = e.responseStarts[:4]
			case "burst":
				for i := 3; i < 6; i++ {
					e.responseStarts[i].StartedAtUnixMS = e.responseStarts[3].StartedAtUnixMS
					e.responseStarts[i].ObservedAtUnixMS = e.responseStarts[3].ObservedAtUnixMS
				}
			case "no gain":
				e.responseStarts[5].ElapsedMS = 380
			case "other phase":
				e.responseStarts[5].InitialDataMS = 830
			case "wrong producer":
				e.snapshot.Records[1].Events[1].RequestID = "other"
				e.snapshot.Records[1].Events[2].RequestID = "other"
			case "wrong start":
				e.snapshot.Records[1].Events[2].StartedAtUnixMS--
			case "window alias":
				row := &e.snapshot.Records[1].Events[1]
				row.RequestID, row.AttemptID = "unrelated", row.RequestID
			case "repeated body":
				rows := e.snapshot.Records[1].Events
				rows[2] = rows[1]
				rows[2].AttemptID = rows[1].RequestID + ":2"
			case "changed peer":
				e.responseStarts[5].chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("DIRECT", 2))
			case "before timeout":
				e.responseStarts[0].StartedAtUnixMS = failed.Events[0].ObservedAtUnixMS - 50
			case "already reviewed":
				e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 100_000, Reserved: []uint16{0, 0, 0}, Rechecks: 1}
			case "spent coverage":
				e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 100_000, Reserved: []uint16{0, 0, 3}}
			case "permission":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "restored":
				e.nativeAuthenticated = false
			case "two failures":
				failed.Summary.FailureCount = 2
				failed.Summary.ConsecutiveFailures = 2
			case "dns":
				x.Query.Target.DNSValidUntilUnixMS = now + 11000
			case "newer failure":
				e.snapshot.Records[1].Events = append(e.snapshot.Records[1].Events, routing.TargetObservation{Key: e.snapshot.Records[1].Key, Outcome: routing.TargetEvidenceFailure, ObservedAtUnixMS: now - 1500, ValidUntilUnixMS: now + 30000})
			case "debit":
				e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 293000, Reserved: []uint16{0, 0, 0}}
			}
			got := p.stageShortExploration(e, f, x, now, nil)
			want := mode == "admit" || mode == "spent coverage" || mode == "dns" || mode == "debit"
			o := got.shortOffer
			if (o != nil && o.candidate == "DIRECT") != want {
				t.Fatalf("unexpected timed-out comparison %+v", o)
			}
			if !want {
				return
			}
			if got.shortBudget.Rechecks != 1 || got.shortBudget.Reserved[2] != map[bool]uint16{true: 3}[mode == "spent coverage"] || o.until <= now || o.until > now+shortSlowRetryMS {
				t.Fatalf("wrong cost or horizon: %+v %+v", o, got.shortBudget)
			}
			if mode == "dns" && o.until != now+11000 || mode == "debit" && o.until != now+7000 {
				t.Fatal("lifetime exceeded")
			}
		})
	}
}

func TestTimeoutReviewOnlyChangesOneEligibleNaturalRequest(t *testing.T) {
	for _, mode := range []string{"normal", "quarantined", "replaced", "healthy again", "cooldown", "changed failure", "different source", "late grant", "evidence expired", "not fresh", "body replaced", "newer reply", "no candidate", "stronger winner", "revoked", "source lost", "different chain", "transfer", "second failure"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x, h := timeoutReviewFixture(t)
			q, now := x.Query, x.ObservedAtUnixMS
			e = p.stageShortExploration(e, f, x, now, nil)
			o := e.shortOffer
			if o == nil || o.candidate != "DIRECT" {
				t.Fatal("no timeout comparison")
			}
			key := runtimeEnhancementLearningKey{Target: q.Target.Identity}
			source := selectionEvidence{view: &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}}, through: now + 5050}
			latest := e
			switch mode {
			case "quarantined":
				h[0].Health.State = routing.PathHealthQuarantined
			case "replaced":
				latest.shortOffer = nil
			case "healthy again":
				h[0].Health.State = routing.PathHealthHealthy
				h[0].Health.ConsecutiveFailures = 0
				h[0].Health.EvidenceCount = 1
				h[0].Health.AvailabilityConfidenceBPS = 8500
			case "cooldown":
				h[0].Health.State = routing.PathHealthUnhealthy
				h[0].Health.CircuitOpenUntilUnixMS = now + 20_000
			case "changed failure":
				h[0].Health.LastObservedUnixMS++
			case "different source":
				h[1].Health.State = routing.PathHealthDegraded
				h[1].Health.ConsecutiveFailures = 1
			case "late grant":
				latest.snapshot.Records[0].Events[0].FailureCode = "dial_refused"
			case "evidence expired":
				latest.responseStarts[5].ValidUntilUnixMS = now
			case "not fresh":
				latest.nativeAuthenticated = false
			case "body replaced":
				latest.snapshot.Records[1].Events[2].RequestID = "other"
			case "newer reply":
				s := latest.responseStarts[2]
				s.AttemptID = "newer"
				s.StartedAtUnixMS = now - 35
				s.ObservedAtUnixMS = now - 1
				s.ElapsedMS = 34
				latest.responseStarts = append(slices.Clone(latest.responseStarts), s)
			case "no candidate":
				h = h[1:]
			case "stronger winner":
				copy := h[1]
				copy.Identity = "HK"
				copy.Health.ResponseStartWaitingP50MS = 29
				h = append(h, copy)
			case "revoked":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "source lost":
				latest.responseStarts[1].chain = runtimeScopedNativeChainCapture{}
			case "different chain":
				latest.responseStarts[4].chain = runtimeScopedNativeChainCapture{}
			case "second failure":
				h[0].Health.ConsecutiveFailures = 2
			}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: latest}})
			ranker, err := routing.PrepareScopedNativeRank(p.profile, p.generation, p.collection.private.planning.Behavior, q.Candidates)
			if err != nil {
				t.Fatal(err)
			}
			match, err := routing.RoutePlanTargetMatchKey(q.Target.Identity)
			if err != nil {
				t.Fatal(err)
			}
			ticket := runtimeScopedSelectionTicket{learner: p, key: key, lease: f.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
			input := routing.ScopedNativeRankInput{Network: p.network, NowUnixMS: now, ValidUntilUnixMS: now + 10_000, MatchKey: match, ProfileFallbackProtocol: routing.TargetTCP, OriginalGroup: []string{"US", "HK"}, HealthObservedAtUnixMS: now, HealthValidUntilUnixMS: now + 9500, Health: h}
			health := RuntimeEnhancementTargetHealth{Health: h}
			if mode == "transfer" {
				health.Trial = &RuntimeEnhancementTransferTrial{}
			}
			before := learningCounts.timeoutReviewClaimed.Load()
			prior := slices.Clone(h)
			ordinary, err := ranker.Rank(input)
			if err != nil {
				t.Fatal(err)
			}
			for i := range 2 {
				result, m, err := ticket.rankWithMeasurements(t.Context(), ranker, input, health, source)
				if err != nil || !slices.Equal(h, prior) {
					t.Fatalf("modified normal health: %v", err)
				}
				if mode == "normal" && i == 0 {
					if learningCounts.timeoutReviewClaimed.Load() != before+1 || m.offer != o || result.Plan.ReasonCode != routing.RoutePlanReasonShortExploration || result.OrderedCandidateIdentities[0] != "DIRECT" || result.OrderedCandidateIdentities[1] != ordinary.OrderedCandidateIdentities[0] || result.Plan.Secondary != nil || result.Plan.ConfidenceBPS != 0 {
						t.Fatalf("invalid timeout review %v", result.OrderedCandidateIdentities)
					}
				} else if m.offer != nil || !slices.Equal(ordinary.OrderedCandidateIdentities, result.OrderedCandidateIdentities) || ordinary.Plan.ReasonCode != result.Plan.ReasonCode {
					t.Fatal("non-eligible request consumed the comparison")
				}
			}
		})
	}
}

// Use the real learner and stream reducer for the join, including the
// sequence suffix on each published body window. The only synthetic part
// after ingest is the subsequent clock and slow alternative's demand.
func TestTimeoutReviewRecognizesIngestedStreamWindows(t *testing.T) {
	svc, learner, lease, q, _, clock := enhancementLearningFixture(t)
	t.Cleanup(func() { _ = svc.Close() })
	q.OriginalCandidateIdentity = q.Candidates[0].Identity
	peer := q.Candidates[1].Identity
	chain := scopedChainCustodyForTest(peer, 1)
	for i := range 2 {
		flow := scopedChainOpenedForTest(t, learner, lease, q, clock, fmt.Sprintf("measured-%d", i), peer, nil, chain)
		facts := responseStartFirstFacts(flow, 50*time.Millisecond)
		clock.Store(facts.ObservedAtUnixMS)
		witness := &responseStartTestWitness{
			enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, valid: true,
			timing: RuntimeEnhancementResponseStartTiming{AttemptID: facts.AttemptID, CandidateIdentity: peer, StartedAtUnixMS: flow.private.facts.StartedAtUnixMS, FinishedAtUnixMS: facts.ObservedAtUnixMS, Elapsed: 55 * time.Millisecond},
		}
		if result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness}); err != nil || result.Accepted != 1 {
			t.Fatal("response ingest", result, err)
		}
		// A second delivery on this same socket cannot fund a second visit.
		scopedTransferWindow(t, learner, flow, clock, 2, 25*time.Millisecond, 40)
	}
	enhancementLearningIngest(t, learner, lease, q, clock, "isolated-timeout", peer, "adapter_error", "dial_timeout")
	timeout := clock.Load()
	key, ok := learner.private.key(lease, q, timeout)
	if !ok {
		t.Fatal("missing learner key")
	}
	e := learner.private.cache.view.Load().entries[key]
	i := e.candidateIndex(peer)
	if i < 0 || len(e.responseStarts) != 2 {
		t.Fatalf("timings=%d, peer=%d", len(e.responseStarts), i)
	}
	var bodies []routing.TargetObservation
	for _, r := range e.snapshot.Records {
		if r.Key.Path == e.paths[i] && r.Key.Level == routing.TargetEvidenceBidirectional {
			bodies = r.Events
		}
	}
	if len(bodies) < 2 || bodies[0].RequestID == "" || bodies[0].RequestID == bodies[0].AttemptID {
		t.Fatal("expected sequenced delivery records")
	}
	now := timeout + 85_000
	d := shortSerialDemand{source: q.OriginalCandidateIdentity, attempt: "slow-2", cadence: measureFirstReply, timeoutAt: timeout}
	var slow []runtimeScopedResponseStart
	for j := range 3 {
		started := timeout + 5000 + int64(j)*35_000
		slow = append(slow, runtimeScopedResponseStart{AttemptID: fmt.Sprintf("slow-%d", j), CandidateIdentity: d.source, StartedAtUnixMS: started, ObservedAtUnixMS: started + 630, ElapsedMS: 630, ValidUntilUnixMS: started + 300_000})
	}
	v := d.visits(slow)
	high, until, proof := e.timeoutReviewProof(q, i, &v, d, now)
	if high != 55 || until <= now || proof == nil || len(proof.attempts) != 2 || proof.attempts[0] == proof.attempts[1] {
		t.Fatalf("two genuine streams did not qualify: high=%d until=%d proof=%+v", high, until, proof)
	}
}
