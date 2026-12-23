package appservice

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Compare a batch only after the offers exist. This exercises the actual
// cross-target budget, never claims these times came from a Native witness.
func claimDiscoveryBatch(t *testing.T, direct bool, waits []uint32, variant string) int {
	t.Helper()
	const now int64 = 20000
	source, challenger := "proxy", "direct"
	if direct {
		source, challenger = challenger, source
	}
	original := routing.ScopedNativeRankCandidate{Identity: "first", Direction: source}
	alternative := routing.ScopedNativeRankCandidate{Identity: "second", Direction: challenger}
	view := &runtimeEnhancementTargetLearningView{baseline: new(trialBaseline), entries: make(map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry), observedAt: now}
	store := new(runtimeScopedSelectionStore)
	q := RuntimeEnhancementTargetQuery{OriginalCandidateIdentity: original.Identity, Candidates: []routing.ScopedNativeRankCandidate{original, alternative}}
	q.SpeedDestination.Family = "ipv4"
	chain := runtimeScopedNativeChainCapture{metadata: RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"first"}}}
	var batch []*runtimeScopedSelectionTicket
	for i, wait := range waits {
		id := fmt.Sprintf("r%d", i)
		q.Target.Identity = routing.TargetIdentity{Kind: routing.TargetDomain, Value: id + ".example", Port: 80, Protocol: routing.TargetTCP}
		key := runtimeEnhancementLearningKey{Target: q.Target.Identity}
		ticket := &runtimeScopedSelectionTicket{key: key, store: store, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}, captures: map[string]runtimeScopedNativeChainCapture{"first": chain}}
		batch = append(batch, ticket)
		s := runtimeScopedResponseStart{StartedAtUnixMS: now - 100 - int64(wait), ElapsedMS: wait, ObservedAtUnixMS: now - 100, interactionEnd: now - 99, ValidUntilUnixMS: now + 9000, interactionFamily: "ipv4", interactionOriginal: "first", CandidateIdentity: "first", AttemptID: id, chain: chain}
		o := &runtimeShortExplorationOffer{issued: now - 98, until: now + 7000, original: "first", candidate: "second", coverage: shortCoverageReservation{source: "first", attempt: id, ordinal: 1}}
		path := trialPath{trialScopeFor(key, q), original}
		sample := trialDelivery{target: key.Target.Value, attempt: id, first: wait, whole: wait + 1, end: s.interactionEnd, until: s.ValidUntilUnixMS}
		prior := s
		switch variant {
		case "priced":
			o.firstMeasurement = true
		case "stale":
			sample.until = now
		case "different chain":
			prior.chain.metadata.AdapterChain = []string{"changed"}
		case "future":
			view.observedAt = now + 1
		case "withdrawn":
			o.coverage.attempt = "other"
		case "second":
			o.coverage.ordinal++
		case "other network":
			path.scope.key.Scope.Network.Generation++
		case "foreign":
			s.interactionOriginal = "other"
		case "missing terminal":
			prior.interactionEnd = 0
		case "open":
			s.interactionEnd = 0
			o.firstMeasurement = true
			o.measure = measureFirstReply
			o.serial = &shortSerialDemand{openings: 1, source: "first", attempt: id}
		}
		view.baseline.add(path, sample)
		view.entries[key] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, responseStarts: []runtimeScopedResponseStart{s}, completedPassive: &runtimeCompletedPassiveHealth{responseStarts: []runtimeScopedResponseStart{prior}}, shortOffer: o}
	}
	n := 0
	for _, ticket := range batch {
		e := view.entries[ticket.key]
		if ticket.claimShort(t.Context(), view, &e, now) {
			n++
			if e.shortOffer.claimedAt.Load() != now {
				t.Fatal("lost admission")
			}
		} else if !ticket.paced || e.shortOffer.claimedAt.Load() != 0 || (e.shortOffer.waitSince.Load() == 0) != (variant == "priced" && ticket.pacingCost) {
			t.Fatal("speculation consumed or queued on refusal")
		}
	}
	return n
}

func TestTrialSlowDiscoveryCohort(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, tc := range []struct {
			name  string
			waits []uint32
			want  int
		}{
			{"slow", []uint32{1518, 1082, 720, 1489, 617, 691}, 6},
			{"stable", []uint32{199, 200, 190, 237, 157, 199}, 1},
			{"two prompt", []uint32{180, 190}, 1},
			{"weak", []uint32{490, 530, 620, 699, 728, 723}, 1},
			{"bounded", []uint32{500, 520, 530, 510, 600, 610, 700, 740}, 3},
		} {
			t.Run(fmt.Sprint(direct, "/", tc.name), func(t *testing.T) {
				if n := claimDiscoveryBatch(t, direct, tc.waits, ""); n != tc.want {
					t.Fatal("admissions", n)
				}
			})
		}
		for _, test := range []string{"stale", "different chain", "other network", "withdrawn", "foreign", "second", "future", "missing terminal", "open"} {
			t.Run(fmt.Sprint(direct, "/", test), func(t *testing.T) {
				n := claimDiscoveryBatch(t, direct, []uint32{600, 655, 675, 695}, test)
				if test == "open" && n != 3 || test != "open" && n > 2 {
					t.Fatal("admissions", n)
				}
			})
		}
	}
}

func TestTrialSingleCostBudgetAndCooldown(t *testing.T) {
	var p trialPacer
	claim := func(owner uint64, tick int64, pace trialCadence, want bool) trialPermit {
		t.Helper()
		x, ok := p.reserve(5, owner, tick, 0, pace, 1)
		if ok != want {
			t.Fatalf("owner=%d at %d admitted=%v", owner, tick, ok)
		}
		return x
	}
	old := claim(1, 10, trialCostly, true)
	old.settle(true)
	claim(2, 11, trialCostly, false)
	claim(3, 10+trialSpanMS, trialUnknown, true).settle(true)
	claim(4, 10+2*trialSpanMS, trialCostly, false)
	old.settle(false)
	claim(5, 10+6*trialSpanMS-1, trialCostly, false)
	claim(5, 10+6*trialSpanMS, trialCostly, true).settle(false)
	claim(6, 11+6*trialSpanMS, trialCostly, true).settle(true)
	claim(7, 11, trialPromising, false)
}

func TestTrialOldestOwnsOnlyFirstSeat(t *testing.T) {
	var p trialPacer
	take := func(owner uint64, at int64, c trialCadence, want bool) {
		t.Helper()
		hold, ok := p.reserve(42, owner, at, 0, c, 1)
		if ok != want {
			t.Fatalf("target=%d got=%v", owner, ok)
		}
		hold.settle(true)
	}
	take(1, 1, trialUnknown, true)
	take(2, 20, trialUnknown, false)
	take(3, 1+trialSpanMS, trialSustained, true)
	take(4, 1+trialSpanMS, trialSustained, true)
	take(5, 1+trialSpanMS, trialSustained, false)
	take(2, 2+trialSpanMS, trialUnknown, true)
}

func TestTrialSustainedConcurrencyAndLateRefund(t *testing.T) {
	var p trialPacer
	held, _ := p.reserve(1, 1234, 1, 0, trialCostly, 1)
	var n atomic.Int32
	var wg sync.WaitGroup
	for i := range 256 {
		wg.Go(func() {
			seat, ok := p.reserve(1, uint64(i+1), 1+trialSpanMS, 0, trialSustained, 1)
			if ok {
				n.Add(1)
				seat.settle(true)
			}
		})
	}
	wg.Wait()
	held.settle(false)
	if n.Load() != 3 {
		t.Fatal("window was overspent or frozen", n.Load())
	}
	if _, ok := p.reserve(1, 9999, 2+trialSpanMS, 0, trialSustained, 1); ok {
		t.Fatal("old refund freed a new seat")
	}
	if _, ok := p.reserve(1, 9999, 1+2*trialSpanMS+trialSpanMS/4, 0, trialCostly, 1); !ok {
		t.Fatal("unconsumed comparison froze the next window")
	}
}

func TestTrialCostGuardDoesNotFreezeIndependentWindows(t *testing.T) {
	var p trialPacer
	expensive, ok := p.reserve(1, 1, 1, 0, trialCostly, trialWidth)
	if !ok {
		t.Fatal("initial comparison")
	}
	expensive.settle(true)
	// Even when the same first owner returns, no second target can
	// take the same costly turn. Other measurements may proceed.
	for i := int64(1); i < 6; i++ {
		tick := 1 + i*trialSpanMS
		seat, ok := p.reserve(1, 2, tick, 0, trialUnknown, trialWidth)
		if !ok {
			t.Fatal("cheap comparison held", i)
		}
		seat.settle(true)
		if _, allowed := p.reserve(1, 2, tick, 0, trialCostly, trialWidth); allowed {
			t.Fatal("cheap seat bypassed costly guard")
		}
		if _, allowed := p.reserve(1, 1, tick, 0, trialCostly, trialWidth); !allowed {
			t.Fatal("existing owner lost its turn")
		}
	}
}

func TestTrialCommittedSeatAndDeferredRequestDoNotAllocate(t *testing.T) {
	var p trialPacer
	hold, ok := p.reserve(1, 1, 100, 0, trialUnknown, 1)
	if !ok {
		t.Fatal("first claim")
	}
	hold.settle(true)
	p.reserve(1, 2, 110, 0, trialUnknown, 1)
	got := testing.AllocsPerRun(50, func() {
		if _, ok := p.reserve(1, 1, 120, 0, trialUnknown, 1); !ok {
			panic("active owner refused")
		}
		if _, ok := p.reserve(1, 3, 120, 0, trialUnknown, 1); ok {
			panic("duplicate admission")
		}
	})
	if got != 0 {
		t.Fatalf("unchanged window allocated %v times", got)
	}
}

func TestTrialReturningCheapSeatCannotBypassCost(t *testing.T) {
	var p trialPacer
	cheap, ok := p.reserve(1, 1, 100, 0, trialUnknown, 1)
	if !ok {
		t.Fatal("first comparison")
	}
	cheap.settle(true)
	if _, ok = p.reserve(1, 1, 101, 0, trialCostly, 1); ok {
		t.Fatal("unmetered costly trial")
	}
	paid, ok := p.reserve(1, 1, 100+trialSpanMS, 0, trialCostly, 1)
	if !ok {
		t.Fatal("new comparison denied")
	}
	second, ok := p.reserve(1, 1, 100+2*trialSpanMS, 0, trialUnknown, 1)
	if !ok {
		t.Fatal("all progress frozen")
	}
	second.settle(true)
	if _, ok = p.reserve(1, 1, 101+2*trialSpanMS, 0, trialCostly, 1); ok {
		t.Fatal("late unsettled owner escaped")
	}
	paid.settle(true)
	if _, ok = p.reserve(1, 1, 102+2*trialSpanMS, 0, trialCostly, 1); !ok {
		t.Fatal("settled owner lost its turn")
	}
}

func TestDiscoveryOpportunityCost(t *testing.T) {
	group := trialRange{5, 121, 232}
	for _, tc := range []struct {
		name                   string
		own, source, candidate trialRange
		want                   bool
	}{
		{"one short receipt", trialRange{1, 180, 188}, group, trialRange{}, true},
		{"prompt repeat", trialRange{2, 85, 188}, group, trialRange{}, true},
		{"independent sustained demand", trialRange{2, 165, 188}, group, trialRange{}, false},
		{"slowdown", trialRange{2, 135, 433}, group, trialRange{}, false},
		{"fast challenger", trialRange{1, 175, 190}, group, trialRange{3, 40, 62}, false},
		{"inconsistent challenger", trialRange{1, 175, 190}, group, trialRange{3, 40, 120}, true},
		{"slower challenger", trialRange{2, 175, 190}, group, trialRange{2, 355, 898}, true},
		{"insufficient peers", trialRange{1, 175, 190}, trialRange{1, 70, 90}, trialRange{}, false},
		{"only a first byte", trialRange{}, group, trialRange{3, 310, 500}, false},
		{"exceptional", trialRange{1, 890, 952}, group, trialRange{3, 1030, 1600}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := trialDemand{firstExchange: true, completed: tc.own}
			if d.deferDiscovery(tc.source, tc.candidate) != tc.want {
				t.Fatal("unexpected price decision")
			}
			d.firstExchange = false
			if d.deferDiscovery(tc.source, tc.candidate) {
				t.Fatal("delayed recovery or confirmation")
			}
		})
	}
}

func TestDiscoveryRecordedCohortBothDirections(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, waits := range [][]uint32{{138, 159, 159, 188, 187, 129}, {166, 163, 148, 202, 231, 143}} {
			if got := claimDiscoveryBatch(t, direct, waits, "priced"); got != 0 {
				t.Fatal("responsive group spent discovery", got)
			}
		}
		if got := claimDiscoveryBatch(t, direct, []uint32{890, 988, 724, 908, 692, 604}, "priced"); got != 6 {
			t.Fatal("sustained demand blocked", got)
		}
	}
}
