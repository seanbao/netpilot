package appservice

import (
	"fmt"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestLearningFunnelReceiptRequiresCommitAndCountsEachPhaseOnce(t *testing.T) {
	svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
	defer svc.Close()
	id := query.Candidates[0].Identity
	flow := scopedChainOpenedForTest(t, learner, lease, query, clock, "timed", id, nil, scopedChainCustodyForTest(id, 1))
	facts := responseStartFirstFacts(flow, 50*time.Millisecond)
	clock.Store(facts.ObservedAtUnixMS)
	w := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, valid: true,
		timing: RuntimeEnhancementResponseStartTiming{AttemptID: facts.AttemptID, CandidateIdentity: id, StartedAtUnixMS: flow.private.facts.ObservedAtUnixMS, FinishedAtUnixMS: facts.ObservedAtUnixMS, Elapsed: 50 * time.Millisecond}}
	batch := []RuntimeEnhancementTargetOutcomeWitness{w}
	before := make(map[string]int64)
	AppendLearningCounts(before)
	check := func(first, closed int64) {
		t.Helper()
		after := make(map[string]int64)
		AppendLearningCounts(after)
		for k, want := range map[string]int64{"learningFirstWithinFifty": first, "learningFirstWithinHundred": 0, "learningTCPClosed": closed, "learningCloseFailed": 0} {
			if got := after[k] - before[k]; got != want {
				t.Fatalf("%s: got %d, want %d", k, got, want)
			}
		}
	}
	// A refused receipt and a replay cannot move a bucket.
	w.current = false
	_, _ = learner.Ingest(t.Context(), batch)
	check(0, 0)
	w.current = true
	if r, err := learner.Ingest(t.Context(), batch); err != nil || r.Accepted != 1 {
		t.Fatal(r, err)
	}
	check(1, 0)
	_, _ = learner.Ingest(t.Context(), batch)
	check(1, 0)
	w.facts = scopedTransferNextFacts(flow, clock, 2, 100*time.Millisecond, 1024)
	w.facts.Kind, w.facts.Windows[0].Terminal = "transport_closed", true
	if r, err := learner.Ingest(t.Context(), batch); err != nil || r.Accepted != 1 {
		t.Fatal(r, err)
	}
	check(1, 1)
	_, _ = learner.Ingest(t.Context(), batch)
	check(1, 1)
}

func TestLearningFunnelBinsAndUnreportedPhases(t *testing.T) {
	if timingBucket(0) != 0 || timingBucket(-time.Second) != 0 {
		t.Fatal("absent timing bucketed")
	}
	for i, ms := range []time.Duration{50, 100, 250, 500, 1000, 3000} {
		if timingBucket(ms*time.Millisecond) != uint8(i+1) || timingBucket(ms*time.Millisecond+1) != uint8(i+2) {
			t.Fatal("bucket boundary", ms)
		}
	}
	var f learningFunnel
	var receipt timingBins
	receipt.observe(RuntimeEnhancementResponseStartTiming{Elapsed: 8 * time.Millisecond})
	f.progress(timingBins{}, receipt)
	next := receipt
	next.observe(RuntimeEnhancementResponseStartTiming{Elapsed: 8 * time.Millisecond, InitialDataElapsed: 100 * time.Millisecond, PayloadElapsed: 1700 * time.Millisecond})
	f.progress(receipt, next)
	f.progress(next, next)
	if f.first[0].Load() != 1 || f.block[1].Load() != 1 || f.payload[5].Load() != 1 || f.exchange[0].Load() != 0 {
		t.Fatal("enrichment or retry counted another first byte, missed a crossing or fabricated an exchange")
	}
}

func TestLearningFunnelCoverageByTargetAndIndependentRound(t *testing.T) {
	var f learningFunnel
	_, e, _, x := shortExplorationFixture(t)
	q, now := x.Query, x.ObservedAtUnixMS
	e.responseStarts = nil
	reply := func(path int, start, end int64) {
		e.responseStarts = append(e.responseStarts, runtimeScopedResponseStart{
			AttemptID: fmt.Sprintf("reply-%d", len(e.responseStarts)), CandidateIdentity: q.Candidates[path].Identity,
			StartedAtUnixMS: now + start, ObservedAtUnixMS: now + start + 1, ElapsedMS: 1, interactionEnd: now + end,
			ValidUntilUnixMS: now + 10000, interactionFamily: q.SpeedDestination.Family, interactionOriginal: q.OriginalCandidateIdentity,
		})
	}
	observe := func() { f.coverage(&e.coverageCounts, e.shortRounds(0, q, now), e.shortRounds(2, q, now)) }
	reply(0, -500, -400)
	reply(0, -1800, -1500)
	reply(0, -1600, -1400)
	reply(0, -900, -600)
	reply(2, -61000, -60000) // exactly at the freshness cutoff
	observe()
	reply(2, -300, -250)
	reply(2, -240, -220)
	reply(1, -210, -190) // other group member cannot supply the third round
	observe()
	if e.shortRounds(0, q, now) != 3 || e.shortRounds(2, q, now) != 2 {
		t.Fatal("counted a stale, overlapping or wrong-path round")
	}
	reply(2, -180, -90)
	observe()
	observe()
	if f.shortTargets.Load() != 1 || f.pairedTargets.Load() != 1 || f.shortEligible.Load() != 4 ||
		f.shortOneSided.Load() != 1 || f.shortInsufficient.Load() != 1 || f.shortPaired.Load() != 2 {
		t.Fatal("confused occurrence coverage with terminal receipts")
	}
}

func TestLearningFunnelSeparatesHistoryReadRankAndAdoption(t *testing.T) {
	var f learningFunnel
	ticket := &runtimeScopedSelectionTicket{historyRead: historyRead{cold: true, exactLookup: true, exact: true}, healthReadStage: "resumed_passive_health"}
	ticket.key.Scope.Network.StableUnderlaySHA256 = speedPriorHash("link")
	f.issued(ticket, routing.TargetUDP)
	f.issued(ticket, routing.TargetTCP)
	f.adopted(ticket, "rank_selected")
	if f.tcpVisits.Load() != 1 || f.restoredVisits.Load() != 1 || f.exactLookups.Load() != 1 || f.exactHit.Load() != 1 || f.exactRanked.Load() != 0 || f.exactAdopted.Load() != 0 {
		t.Fatal("a read was counted as an executed preference")
	}
	ticket.ranked.Plan.ReasonCode = routing.RoutePlanReasonInteractionHistory
	ticket.interaction = &interactionRow{}
	f.issued(ticket, routing.TargetTCP)
	f.adopted(ticket, "ordered_prebusiness_fallback")
	if f.exactRanked.Load() != 1 || f.exactAdopted.Load() != 0 {
		t.Fatal("fallback counted as adoption")
	}
	ticket.revisit = true
	ticket.historyRead = historyRead{cold: true, session: true}
	f.issued(ticket, routing.TargetTCP)
	f.adopted(ticket, "rank_selected")
	ticket.revisit = false
	ticket.interaction = nil
	ticket.recentDelivery = &firstDelivery{}
	ticket.historyRead = historyRead{short: true}
	f.issued(ticket, routing.TargetTCP)
	f.adopted(ticket, "rank_selected")
	if f.sessionHit.Load() != 1 || f.sessionAdopted.Load() != 1 || f.shortHit.Load() != 1 || f.shortRanked.Load() != 1 || f.shortAdopted.Load() != 1 ||
		f.exactAdopted.Load() != 0 || f.exactRanked.Load() != 1 {
		t.Fatal("exact, session and short history overlap")
	}
}

func TestLearningFunnelPruneAndRepeatedRace(t *testing.T) {
	var f learningFunnel
	v := (*runtimeEnhancementTargetLearningView)(nil).successor(500)
	for i := 0; i < maxRuntimeEnhancementTargetPairs+2; i++ {
		k := runtimeEnhancementLearningKey{DNSContextID: fmt.Sprint(i)}
		until := int64(1000)
		if i == 0 {
			until = 500
		}
		v.entries[k] = runtimeEnhancementTargetLearningEntry{lastUsed: int64(i), order: k.DNSContextID,
			snapshot: routing.TargetEvidenceSnapshot{Records: []routing.TargetEvidenceRecord{{Summary: routing.TargetEvidenceSummary{ValidUntilUnixMS: until}}}}}
	}
	d := learningChurn{added: int64(len(v.entries))}
	d.expired, d.evicted = pruneEnhancementLearningView(v, 500, nil)
	a := &RuntimeEnhancementTLSHelloRace{WinnerAttemptID: "one", ObservedAtUnixMS: 50}
	b := &RuntimeEnhancementTLSHelloRace{WinnerAttemptID: "two", ObservedAtUnixMS: 70}
	c := &RuntimeEnhancementTLSHelloRace{WinnerAttemptID: "three", ObservedAtUnixMS: 120}
	d.race(nil, a, 10)
	d.race(a, a, 10)
	d.race(a, b, 40)
	d.race(b, c, 80)
	if f.targetsExpired.Load() != 0 || f.tlsRaces.Load() != 0 {
		t.Fatal("staged counters leaked")
	}
	f.publish(d)
	if f.targetsEvicted.Load() != 1 || f.targetsExpired.Load() != 1 || f.targetsAdded.Load() != maxRuntimeEnhancementTargetPairs+2 ||
		f.tlsRaces.Load() != 3 || f.tlsRepeated.Load() != 1 {
		t.Fatal("expiry, eviction or race accounting", d)
	}
}

func TestLearningFunnelCountsOnlyCommittedInteractionChanges(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	core := s.stateStore().coreState
	saved, removed := funnel.historySaved.Load(), funnel.historyWithdrawn.Load()
	apply := func(commit bool, row interactionRow) {
		t.Helper()
		tx, err := core.history.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		c := interactionChanges{before: core.interactions.Load()}
		if err := c.apply(tx, []interactionRow{row}); err != nil {
			t.Fatal(err)
		}
		if !commit {
			return
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if c.next != nil {
			core.publishInteractions(c)
		}
	}
	r := testInteractionRow(1, 50000)
	apply(false, r)
	apply(true, r)
	apply(true, r)
	r.winner = ""
	apply(false, r)
	r.observed--
	apply(true, r)
	if funnel.historySaved.Load() != saved+1 || funnel.historyWithdrawn.Load() != removed {
		t.Fatal("rollback, duplicate or older receipt changed history counts")
	}
	r.observed += 2
	apply(true, r)
	apply(true, r)
	if funnel.historyWithdrawn.Load() != removed+1 {
		t.Fatal("withdrawing the same record twice was not idempotent")
	}
}
