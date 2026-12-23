package appservice

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestPlainOpeningClaimNeedsOwnedColdPair(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, mode := range []string{"valid", "before TLS check", "not claimed", "wrong order", "transfer", "parallel revoked", "paused", "late", "held", "retired", "blocked", "no batch", "covered", "history", "inactive", "wrong identity", "another target"} {
			t.Run(fmt.Sprintf("direct=%t/%s", direct, mode), func(t *testing.T) {
				f := newSiblingFixture(t, direct)
				f.rank(t)
				p := f.ticket.private
				p.siblingTiming = nil
				p.observation = measureFirstReply
				first, second := p.ranked.OrderedCandidateIdentities[0], p.ranked.OrderedCandidateIdentities[1]
				if mode != "before TLS check" {
					f.ticket.NoteNonTLSOpening()
				}
				switch mode {
				case "not claimed":
					p.raceCandidates.Store(0)
				case "wrong order":
					first, second = second, first
				case "transfer":
					p.health.TransferComparison = &routing.TargetTransferComparison{}
				case "parallel revoked":
					no := false
					p.lease.private.binding.Permissions.Hedge = &no
				case "paused":
					p.historyHold = "history_paused"
				case "late":
					p.until = p.issued
				case "held":
					p.opening.comparing.Store(true)
				case "retired":
					p.retired.Store(true)
				case "blocked":
					p.store.plainDials.claim(1, 2)
					p.store.plainDials.claim(1, 2)
				case "no batch":
					p.opening = nil
				case "covered":
					p.learner.cache.view.Load().entries[p.key] = runtimeEnhancementTargetLearningEntry{}
				case "history":
					p.ranked.Plan.ReasonCode = routing.RoutePlanReasonInteractionHistory
				case "inactive":
					p.store.release(f.ticket)
				case "wrong identity":
					second = "wrong"
				case "another target":
					p.key.Target.Port++
				}
				delay, complete := f.ticket.ClaimPlainTCPRace(first, second)
				if mode != "valid" {
					if complete != nil || delay != 0 {
						t.Fatal("crossed boundary")
					}
					return
				}
				if complete == nil || delay != routing.OpeningHedgeDelayMS*time.Millisecond || !p.opening.comparing.Load() {
					t.Fatal("claim declined")
				}
				complete()
				if p.opening.comparing.Load() {
					t.Fatal("held after release")
				}
				p.opening.comparing.Store(true)
				complete()
				if !p.opening.comparing.Load() {
					t.Fatal("late release touched a new owner")
				}
				p.opening.comparing.Store(false)
				if _, again := f.ticket.ClaimPlainTCPRace(first, second); again != nil {
					t.Fatal("duplicate")
				}
			})
		}
	}
}

func TestPlainOpeningBoundedAcrossTargets(t *testing.T) {
	var b plainDialBudget
	var count atomic.Int64
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if release := b.claim(10, 2); release != nil {
				count.Add(1)
				release()
			}
		})
	}
	wg.Wait()
	if count.Load() != 2 || b.claim(10+trialSpanMS-1, 2) != nil {
		t.Fatal("charge duplicated", count.Load())
	}
	release := b.claim(10+trialSpanMS, 1)
	if release == nil || b.claim(10+4*trialSpanMS, 1) != nil {
		t.Fatal("active dial outlived its slot")
	}
	release()
	next := b.claim(10+4*trialSpanMS, 1)
	if next == nil || release() || b.claim(10+8*trialSpanMS, 1) != nil {
		t.Fatal("stale release cleared a new dial")
	}
	next()
}

func TestPlainOpeningPriceFadesAndReverses(t *testing.T) {
	makePrice := func(ms uint32, age int64) (p deliveryProfile) {
		for range 3 {
			p.includeDelivery(trialDelivery{first: ms, whole: ms + 3, end: 40000 - age}, 40000)
		}
		return p
	}
	low, high := makePrice(40, 0), makePrice(700, 0)
	fast, width := high.dialTerms(low)
	slow, narrow := low.dialTerms(high)
	if fast >= 10 || slow <= 10 || fast+slow != 20 || width != 2 || narrow != 1 {
		t.Fatal("symmetric timing", fast, slow, width, narrow)
	}
	late, _ := high.dialTerms(makePrice(40, 15000))
	if late <= fast || late >= 10 {
		t.Fatal("old receipt did not fade", late)
	}
	for _, candidate := range []deliveryProfile{{}, makePrice(40, 30000), makePrice(700, 0), makePrice(40, -1)} {
		if delay, w := high.dialTerms(candidate); delay != 10 || w != 2 {
			t.Fatal("borrowed measurement", delay, w)
		}
	}
	low.includeDelivery(trialDelivery{first: 5, whole: 710, end: 40000}, 40000)
	if high.advantageOver(low) != 0 || low.advantageOver(high) != 0 {
		t.Fatal("unstable price")
	}
}

func TestNetworkOpeningPartialCredit(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, mode := range []string{"qualified", "borderline", "one extreme", "insufficient", "past", "another protocol"} {
			t.Run(fmt.Sprintf("direct=%t/%s", direct, mode), func(t *testing.T) {
				f, keys := networkOpeningFixture(t, direct, "ok")
				st := f.ticket.private
				v := st.learner.cache.view.Load()
				for i, k := range keys {
					d := v.entries[k].recentDelivery
					d.upper = 185
					switch mode {
					case "borderline":
						d.upper = 221
					case "one extreme":
						if i == 1 {
							d.upper = 440
						}
					case "insufficient":
						if i == 1 {
							d.lower = 197
						}
					case "past":
						d.until = st.issued + 4000
					case "another protocol":
						st.facts.Query.Target.Identity.Protocol = routing.TargetUDP
					}
				}
				in := f.in
				st.applyInteraction(&in, st.issued+5000)
				if (st.endpoint != nil) != (mode == "qualified") {
					t.Fatal("unexpected admission")
				}
			})
		}
	}
}

func TestNetworkOpeningBoundedFollowup(t *testing.T) {
	var store runtimeScopedSelectionStore
	if store.claimNetworkPrediction(true, 10) || !store.claimNetworkPrediction(false, 12) {
		t.Fatal("out-of-order claim")
	}
	if store.claimNetworkPrediction(false, 13) {
		t.Fatal("first claim repeated")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 128 {
		wg.Go(func() {
			if store.claimNetworkPrediction(true, 20) {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 || store.claimNetworkPrediction(true, 20+responseComparisonTTLMS) {
		t.Fatal("unbounded follow-up", wins.Load())
	}
	if !store.claimNetworkPrediction(false, 21+responseComparisonTTLMS) {
		t.Fatal("new horizon blocked")
	}
}
