package appservice

import (
	"slices"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func delayedWinnerFixture(t *testing.T) (runtimeEnhancementTargetLearningEntry, *runtimeScopedSelectionTicket) {
	t.Helper()
	entry := runtimeEnhancementTargetLearningEntry{}
	entry.snapshot.Limits = routing.DefaultTargetEvidenceLimits()
	ticket := &runtimeScopedSelectionTicket{captures: make(map[string]runtimeScopedNativeChainCapture)}
	for _, id := range []string{"first", "second", "other"} {
		rows := shortChangeSamples(t, id, 1000, 22, 23, 25)
		entry.candidates = append(entry.candidates, routing.ScopedNativeRankCandidate{Identity: id})
		entry.responseStarts = append(entry.responseStarts, rows...)
		ticket.captures[id] = rows[0].chain
	}
	return entry, ticket
}

func recordDelayedWin(e *runtimeEnhancementTargetLearningEntry, ticket *runtimeScopedSelectionTicket, start int64, second string, lead, until int64) {
	ticket.issued = start
	r := RuntimeEnhancementTLSHelloRace{PrimaryCandidateIdentity: "first", SecondaryCandidateIdentity: second,
		WinnerCandidateIdentity: second, ObservedAtUnixMS: start + 400, UnansweredLeadMS: lead}
	e.observeDelayedWinner(r, ticket, until, r.ObservedAtUnixMS)
}

func TestDelayedWinnerWithdrawsOnlyStaleTiming(t *testing.T) {
	e, ticket := delayedWinnerFixture(t)
	// An overlapping burst and multiple phases of one socket count once.
	for i := int64(0); i < 32; i++ {
		recordDelayedWin(&e, ticket, 3000+i, "second", 350, 0)
	}
	if e.delayedWinner == nil || e.delayedWinner.run.rounds != 1 {
		t.Fatal("parallel sockets established multiple independent rounds")
	}
	recordDelayedWin(&e, ticket, 4000, "second", 350, 0)
	earlier := e
	recordDelayedWin(&e, ticket, 5000, "second", 350, 0)
	if e.responseCut("first") != 5400 || earlier.responseCut("first") != 0 || earlier.delayedWinner.run.rounds != 2 ||
		len(e.responseStarts) != 9 || e.responseCut("other") != 0 || e.responseCut("second") != 0 {
		t.Fatal("cut leaked into history, a published view, or another path")
	}
	newer := shortChangeSamples(t, "first", 6000, 410, 405, 419)
	e.responseStarts = append(slices.Clone(e.responseStarts), newer...)
	now := int64(7900)
	for _, samples := range [][]runtimeScopedResponseStart{
		scopedResponseStartSamples(e, "first", now, true),
		scopedResponseStartPageSamples(e, "first", now, true, nil),
	} {
		if len(samples) != 3 || samples[0].AttemptID != newer[0].AttemptID {
			t.Fatalf("stale response returned or fresh reply lost: %+v", samples)
		}
	}
	if len(scopedResponseStartSamples(e, "first", now, false)) != 6 || len(scopedResponseStartSamples(e, "other", now, true)) != 3 {
		t.Fatal("lost raw diagnostics or unrelated measurements")
	}
}

func TestDelayedWinnerRequiresSameCurrentPair(t *testing.T) {
	for _, tc := range []string{"short_lead", "impossible", "expired", "expired_first_round", "reply", "new_challenger", "new_generation", "stale_wait", "too_few", "no_capture"} {
		t.Run(tc, func(t *testing.T) {
			e, ticket := delayedWinnerFixture(t)
			recordDelayedWin(&e, ticket, 3000, "second", 350, 0)
			recordDelayedWin(&e, ticket, 4000, "second", 350, 0)
			lead, until, start := int64(350), int64(0), int64(5000)
			second := "second"
			switch tc {
			case "short_lead":
				lead = 10
			case "impossible":
				lead = 900
			case "expired":
				until = 5300
			case "expired_first_round":
				e.delayedWinner = nil
				recordDelayedWin(&e, ticket, 3000, "second", 350, 4500)
				recordDelayedWin(&e, ticket, 4000, "second", 350, 0)
			case "reply":
				e.responseStarts = append(e.responseStarts, shortChangeSamples(t, "first", 4500, 19)...)
			case "new_challenger":
				second = "other"
			case "new_generation":
				updated, ok := scopedNativeChainCapture(scopedChainCustodyForTest(second, 2))
				if !ok {
					t.Fatal("capture")
				}
				ticket.captures[second] = updated
			case "stale_wait":
				e.responseStarts[0].ValidUntilUnixMS = 5100
			case "too_few":
				e.responseStarts[0].ElapsedMS = 490
			case "no_capture":
				delete(ticket.captures, second)
			}
			recordDelayedWin(&e, ticket, start, second, lead, until)
			if e.responseCut("first") != 0 {
				t.Fatal("unconfirmed reversal retired current evidence")
			}
		})
	}
}
