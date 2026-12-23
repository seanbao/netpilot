package appservice

import (
	"fmt"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestBurstComparisonIndependentOfUnrelatedFirstRead(t *testing.T) {
	const now = 16500
	e := runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true,
		candidates: []routing.ScopedNativeRankCandidate{{Identity: "one"}, {Identity: "two"}, {Identity: "three"}}}
	base := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 30000}
	for i, c := range e.candidates {
		chain, ok := scopedNativeChainCapture(scopedChainCustodyForTest(c.Identity, 1))
		if !ok {
			t.Fatal("missing chain")
		}
		base.Health = append(base.Health, routing.ScopedNativeRankHealth{Identity: c.Identity, Health: routing.PathHealth{
			State: routing.PathHealthHealthy, EvidenceCount: 3, ResponseStartSampleCount: 3,
		}})
		for j := range 3 {
			start := int64(1000 * (1 + 3*i + j))
			slot := runtimeScopedResponseStart{CandidateIdentity: c.Identity, AttemptID: fmt.Sprint(start), StartedAtUnixMS: start,
				ObservedAtUnixMS: start + 15, ElapsedMS: 15, ValidUntilUnixMS: start + 27000, chain: chain,
				burst: deliveryBurst{measureMiddle, 480, start + 490}}
			if i == 1 {
				slot.burst = deliveryBurst{}
			}
			if i == 2 {
				slot.burst = deliveryBurst{measureMiddle, 130, start + 140}
			}
			e.responseStarts = append(e.responseStarts, slot)
		}
	}
	e.completedPassive = &runtimeCompletedPassiveHealth{responseStarts: e.responseStarts}
	e.burstCosts = e.compareBursts(now)
	if e.burstCosts == nil || len(e.burstCosts.values) != 2 || e.burstCosts.best != "three" {
		t.Fatal(e.burstCosts)
	}
	for _, tc := range []string{"eligible", "body", "short", "unhealthy", "expired"} {
		t.Run(tc, func(t *testing.T) {
			in := base
			in.Health = append([]routing.ScopedNativeRankHealth(nil), base.Health...)
			through := int64(now + 1)
			switch tc {
			case "body":
				in.Health[1].Health.Initial64KiBSampleCount = 3
			case "short":
				in.Health[0].Health.ShortExchangeSampleCount = 3
				in.Health[2].Health.ShortExchangeSampleCount = 3
			case "unhealthy":
				in.Health[2].Health.State = routing.PathHealthDegraded
			case "expired":
				through = e.burstCosts.until
			}
			var ticket runtimeScopedSelectionTicket
			ok := e.applyBurstCosts(&ticket, &in, through)
			if ok != (tc == "eligible") || in.ArrivalCosts["two"] != 0 || ok && (in.ArrivalCosts["one"] != 480 || in.ArrivalCosts["three"] != 130 || in.ValidUntilUnixMS != 28000) || !ok && (len(in.ArrivalCosts) > 0 || ticket.phase != "") {
				t.Fatal("unexpected delivery projection", ok, in.ArrivalCosts, in.ValidUntilUnixMS)
			}
		})
	}
}

func TestBurstRecoveryNeedsThreeIndependentDeliveriesAndFreshRival(t *testing.T) {
	capture, ok := scopedNativeChainCapture(scopedChainCustodyForTest("relay", 1))
	if !ok {
		t.Fatal("missing chain")
	}
	const now = 6000
	for _, name := range []string{"one delay", "different band", "too few", "peer earlier", "peer improved", "two delays", "extreme", "one missing", "mixed", "overlap", "expired", "cut", "duplicate", "epoch", "newer clean"} {
		t.Run(name, func(t *testing.T) {
			var rows burstRows
			for i := range rows {
				start := int64(4000 - 1000*i)
				rows[i] = &runtimeScopedResponseStart{CandidateIdentity: "p", AttemptID: fmt.Sprint(i), StartedAtUnixMS: start,
					ObservedAtUnixMS: start + 20, ValidUntilUnixMS: start + 12000, ElapsedMS: 20,
					burst: deliveryBurst{measureMiddle, 100, start + 101}, chain: capture}
			}
			rows[0].burst = deliveryBurst{measureMiddle, 629, 4630}
			paid, cut := int64(5000), int64(0)
			rival := uint32(480)
			want := uint32(0)
			switch name {
			case "one delay":
				want = 233
			case "different band":
				rows[0].burst.phase = measureLarge
				want = 100
			case "too few":
				rows[3] = nil
			case "peer earlier":
				paid = 4630
			case "peer improved":
				rival = 127
			case "two delays":
				rows[1].burst = deliveryBurst{measureMiddle, 553, 3560}
			case "extreme":
				rows[0].burst = deliveryBurst{measureMiddle, 1500, 5500}
				paid = 5700
			case "one missing":
				rows[0].burst = deliveryBurst{}
			case "mixed":
				rows[2].burst.phase = measureLarge
			case "overlap":
				rows[1].burst.closed = rows[0].StartedAtUnixMS
			case "expired":
				rows[3].ValidUntilUnixMS = now
			case "cut":
				cut = 1001
			case "duplicate":
				rows[3].AttemptID = rows[0].AttemptID
			case "epoch":
				rows[0].chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("relay", 2))
			case "newer clean":
				rows[0].burst = deliveryBurst{measureMiddle, 100, 4101}
				rows[1].burst = deliveryBurst{measureMiddle, 629, 3630}
				paid = 3700
				want = 233
			}
			got, expiry := rows.recovery(measureMiddle, now, cut, paid, rival)
			if got != want || got != 0 && expiry != 13000 {
				t.Fatal(got, want, expiry)
			}
		})
	}
}

func TestBurstEligibilityAndFreshness(t *testing.T) {
	cap, ok := scopedNativeChainCapture(scopedChainCustodyForTest("relay", 1))
	if !ok {
		t.Fatal("missing chain")
	}
	sample := func(i int) runtimeScopedResponseStart {
		start := int64(1000 * i)
		return runtimeScopedResponseStart{CandidateIdentity: "p", AttemptID: fmt.Sprint(i), StartedAtUnixMS: start, ObservedAtUnixMS: start + 20, ValidUntilUnixMS: start + 12000, ElapsedMS: 20, burst: deliveryBurst{measureMiddle, 460, start + 500}, chain: cap}
	}
	const now = 3700
	for _, name := range []string{"current", "reordered", "stale", "overlap", "other band", "other protocol", "outlier", "duplicate", "different epoch", "new reply", "new burst", "zero"} {
		t.Run(name, func(t *testing.T) {
			rows := []runtimeScopedResponseStart{sample(1), sample(2), sample(3)}
			switch name {
			case "reordered":
				rows[1], rows[2] = rows[2], rows[1]
			case "stale":
				rows[0].ValidUntilUnixMS = now
			case "overlap":
				rows[0].burst.closed = rows[1].StartedAtUnixMS
			case "other band":
				rows[1].burst.phase = measureLarge
			case "other protocol":
				rows[2].burst = deliveryBurst{}
			case "outlier":
				rows[0].burst.ms = 82
			case "duplicate":
				rows[0].AttemptID = rows[2].AttemptID
			case "different epoch":
				rows[1].chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("relay", 2))
			case "new reply":
				rows = append(rows, runtimeScopedResponseStart{CandidateIdentity: "p", AttemptID: "4", StartedAtUnixMS: 3600})
			case "new burst":
				rows = append(rows, sample(4))
			case "zero":
				rows[1].burst.ms = 0
			}
			e := runtimeEnhancementTargetLearningEntry{responseStarts: rows}
			got := e.burstDeadline("p", "3", measureMiddle, now)
			if name == "current" || name == "reordered" {
				if got != 13000 {
					t.Fatal(got)
				}
			} else if got != 0 {
				t.Fatal("stale or mixed opportunity", got)
			}
		})
	}
}

func TestTransferProtectionIndependentOfRing(t *testing.T) {
	for _, trial := range []string{"startup", "progressing", "expired", "retired", "replaced"} {
		t.Run(trial, func(t *testing.T) {
			e := runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true}
			e.lastTLSHelloRace = &RuntimeEnhancementTLSHelloRace{WinnerAttemptID: "a", WinnerCandidateIdentity: "winner", ObservedAtUnixMS: 1050, ClientHelloToServerHelloUS: 9000}
			old := runtimeScopedResponseStart{CandidateIdentity: "winner", AttemptID: "a", StartedAtUnixMS: 1000, ValidUntilUnixMS: 21000}
			e.retainDeliveryAnchor(old, 2000)
			for i := range 3 {
				r := old
				r.StartedAtUnixMS = int64(3000 + 2000*i)
				r.ObservedAtUnixMS = r.StartedAtUnixMS + 500
				r.AttemptID = fmt.Sprint(i)
				r.InitialDataMS = 480
				r.PayloadMS = 770
				r.tail = deliveryTail{900, 700 << 10}
				if trial == "startup" {
					r.PayloadMS = 481
					r.tail.closedMS = 486
				}
				e.responseStarts = append(e.responseStarts, r)
			}
			p := shortCoverage{measure: measurePayload, matchedFallback: true, responses: e.responseStarts, primary: e.responseStarts[2], now: 9000}
			if trial == "expired" {
				e.deliveryAnchor.until = p.now
			}
			if trial == "replaced" {
				e.lastTLSHelloRace.WinnerAttemptID = "other"
			}
			if trial == "retired" {
				e.deliveryAnchor.start = -1
			}
			if got := e.preserveMeasuredDelivery(&p); got != (trial == "progressing") {
				t.Fatal(got)
			}
		})
	}
}

func Test8371ServiceOpeningRequiresIndependentLiveCorroboration(t *testing.T) {
	for _, origin := range []bool{true, false} {
		for _, mode := range []string{"matched", "no alias", "conflict", "same batch", "cost reversed", "missing costs", "withdrawn"} {
			t.Run(fmt.Sprintf("direct=%t/%s", origin, mode), func(t *testing.T) {
				f := newSiblingFixture(t, origin)
				st := f.ticket.private
				q := st.facts.Query
				rows := f.v.related[f.keys.service]
				for _, r := range rows {
					r.slowLower, r.slowMedian = 910, 980
				}
				switch mode {
				case "same batch":
					rows[1].first = rows[0].first
					rows[1].observed = rows[0].observed
				case "no alias":
					rows[0].alias = ""
				case "conflict":
					rows[2].winner, rows[2].other = rows[2].other, rows[2].winner
				}
				now := st.issued
				v := st.learner.cache.view.Load()
				v.observedAt = now
				v.baseline = new(trialBaseline)
				st.captures = map[string]runtimeScopedNativeChainCapture{}
				for _, c := range q.Candidates {
					id := c.Identity
					capture, ok := scopedNativeChainCapture(scopedChainCustodyForTest(id, 1))
					if !ok {
						t.Fatal("chain")
					}
					st.captures[id] = capture
					path := trialPath{trialScopeFor(st.key, q), c}
					ms := uint32(82)
					if (id == q.OriginalCandidateIdentity) != (mode == "cost reversed") {
						ms = 670
					}
					if mode == "missing costs" {
						continue
					}
					for i := range 2 {
						k := st.key
						k.Target.Value = fmt.Sprintf("%s%d", id, i)
						rec := runtimeScopedResponseStart{CandidateIdentity: id, AttemptID: k.Target.Value, StartedAtUnixMS: now - 1000, ValidUntilUnixMS: now + 20000, interactionEnd: now - 10, chain: capture}
						v.entries[k] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, completedPassive: &runtimeCompletedPassiveHealth{responseStarts: []runtimeScopedResponseStart{rec}}}
						v.baseline.add(path, trialDelivery{k.Target.Value, rec.AttemptID, now - 10, now + 20000, ms, ms + 10})
					}
				}
				ranker, err := st.learner.candidateRanker(q.Candidates, true)
				if err != nil {
					t.Fatal(err)
				}
				rank, _, err := st.rankWithMeasurements(t.Context(), ranker, f.in, RuntimeEnhancementTargetHealth{}, selectionEvidence{through: now + 5000, unseen: true})
				if err != nil {
					t.Fatal(err)
				}
				chosen := rank.OrderedCandidateIdentities[0]
				if mode != "matched" && mode != "withdrawn" {
					if chosen != q.OriginalCandidateIdentity {
						t.Fatal("unsafe prediction", chosen)
					}
					return
				}
				if chosen == q.OriginalCandidateIdentity || rank.Plan.ReasonCode != routing.RoutePlanReasonInteractionHistory || st.servicePrediction == nil {
					t.Fatal("missing scoped prediction", rank.Plan.ReasonCode)
				}
				if mode == "withdrawn" {
					f.v.remove(rows[1].key)
					if st.historyCurrent() {
						t.Fatal("withdrawn vote in use")
					}
				}
			})
		}
	}
}
