package appservice

import (
	"slices"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestTrialChallengersUseOnlyTiedUnmeasuredAuthorizedMembers(t *testing.T) {
	var e runtimeEnhancementTargetLearningEntry
	ticket := runtimeScopedSelectionTicket{captures: map[string]runtimeScopedNativeChainCapture{}}
	k := &ticket.key
	k.Target.Value = "new.test"
	q := &ticket.facts.Query
	q.OriginalCandidateIdentity = "DIRECT"
	v := &runtimeEnhancementTargetLearningView{baseline: new(trialBaseline), entries: make(map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry)}
	ids := []string{"costly", "unseen", "prompt", "variable"}
	for i, id := range ids {
		c := routing.ScopedNativeRankCandidate{Identity: id, Direction: "proxy", SemanticSHA256: strings.Repeat(id[:1], 64)}
		q.Candidates = append(q.Candidates, c)
		meta, ok := scopedNativeChainCapture(scopedChainCustodyForTest(id, 1))
		if !ok {
			t.Fatal("missing capture")
		}
		ticket.captures[id] = meta
		path := trialPath{trialScopeFor(*k, *q), c}
		for n, ms := range [][]uint32{{611, 660}, {}, {90, 112}, {92, 750}}[i] {
			key := *k
			key.Target.Value = id + string(rune('a'+n))
			rec := runtimeScopedResponseStart{CandidateIdentity: id, AttemptID: key.Target.Value, StartedAtUnixMS: 1, ValidUntilUnixMS: 9000, interactionEnd: 1000, chain: meta}
			v.entries[key] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, completedPassive: &runtimeCompletedPassiveHealth{responseStarts: []runtimeScopedResponseStart{rec}}}
			v.baseline.add(path, trialDelivery{key.Target.Value, rec.AttemptID, 1000, 9000, ms, ms + 1})
		}
	}
	e.candidates = q.Candidates
	want := []string{"prompt", "costly", "unseen", "variable"}
	if got := ticket.orderChallengers(v, &e, slices.Clone(ids), 1100); !slices.Equal(got, want) {
		t.Fatal("fastest eligible peer was not invited", got)
	}
	if got := ticket.orderChallengers(v, &e, slices.Clone(ids[:2]), 1100); !slices.Equal(got, []string{"unseen", "costly"}) {
		t.Fatal("slow prior displaced unknown", got)
	}
	if v.untriedCost(*k, *q, q.Candidates[2], 1100) != challengerPrompt || v.untriedCost(*k, *q, q.Candidates[3], 1100) != challengerUnknown {
		t.Fatal("serial/handshake confidence differs")
	}
	e.tlsComparedAt[0] = 1010
	if got := ticket.orderChallengers(v, &e, slices.Clone(ids), 1100); !slices.Equal(got, ids) {
		t.Fatal("confirmation lost priority", got)
	}
	e.tlsComparedAt[0] = 0
	if got := ticket.orderChallengers(v, &e, slices.Clone(ids), 9000); !slices.Equal(got, ids) {
		t.Fatal("expired comparison", got)
	}
	k.Scope.Network.AndroidNetworkGeneration++
	if got := ticket.orderChallengers(v, &e, slices.Clone(ids), 1100); !slices.Equal(got, ids) {
		t.Fatal("another network influenced a challenger", got)
	}
}

func TestFirstDeliveryRequiresRelativeAndAbsoluteLead(t *testing.T) {
	for _, pair := range [][2]uint32{{24, 230}, {100, 400}, {48, 199}} {
		if !clearFirstDelivery(pair[0], pair[1]) {
			t.Error("credible delivery ignored", pair)
		}
	}
	for _, pair := range [][2]uint32{{0, 600}, {95, 375}, {20, 162}, {110, 500}, {208, 230}, {90, 30001}} {
		if clearFirstDelivery(pair[0], pair[1]) {
			t.Error("unreliable delivery used", pair)
		}
	}
}

func TestFirstDeliveryPreservesConfirmableInteraction(t *testing.T) {
	burst := func() bool { return true }
	if !bridgeFirstDelivery(true, 1, 32, 240, burst) || bridgeFirstDelivery(true, 1, 60, 215, burst) {
		t.Fatal("overlap may defer more sampling, never determine the winner")
	}
	first := firstDelivery{winner: "member", against: "default", started: 10, attempt: "first"}
	next := first
	next.attempt = "other"
	if !first.sameTrial(&first) || first.sameTrial(&next) {
		t.Fatal("same millisecond admission reused an unrelated observation")
	}
	for originals := 1; originals <= shortExplorationSamples; originals++ {
		if bridgeFirstDelivery(true, originals, 32, 240, nil) != (originals == shortExplorationSamples) {
			t.Fatal("ordinary lead must allow original-side confirmation", originals)
		}
		if !bridgeFirstDelivery(false, originals, 32, 240, nil) ||
			!bridgeFirstDelivery(true, originals, 32, 720, nil) {
			t.Fatal("unavailable persistence or a severe wait delayed a clear lead", originals)
		}
		if bridgeFirstDelivery(false, originals, 60, 215, nil) || bridgeFirstDelivery(true, originals, 60, 215, nil) {
			t.Fatal("ambiguous delivery became a preference", originals)
		}
	}
}

func TestConfirmationWindowEndsByIndependentRounds(t *testing.T) {
	r := func(start, end int64) runtimeScopedResponseStart {
		return runtimeScopedResponseStart{StartedAtUnixMS: start, ObservedAtUnixMS: start + 7, ElapsedMS: 7, interactionEnd: end}
	}
	trial := r(180, 210)
	trial.explored = true
	rows := []runtimeScopedResponseStart{r(60, 100), r(130, 145), r(100, 165), r(125, 132), trial, r(214, 232)}
	if confirmedWindowComplete(rows, 100) {
		t.Fatal("overlap and paid samples counted as independent serving rounds")
	}
	rows = append(rows, r(240, 261))
	if !confirmedWindowComplete(rows, 100) || rows[1].StartedAtUnixMS != 130 || confirmedWindowComplete(rows, 200) {
		t.Fatal("new disjoint receipts did not end precisely the old pause")
	}
}
