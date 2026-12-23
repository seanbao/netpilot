package appservice

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestCandidateWindowDirectBackupDoesNotStopAtFirstHealthyDirect(t *testing.T) {
	p, seed, flow, input := directShortFixture(t)
	learner := &RuntimeEnhancementTargetLearner{private: p}
	lease, q, now := flow.lease, input.Query, input.ObservedAtUnixMS
	lease.private.binding.Scope.Rule.Kind = "Match" // Native rule descriptor.
	p.collection.private.catalog.NativeRules[0].RuleKind = "Match"
	q.CandidateWindow = 1
	hint := q
	hint.CandidateWindow, hint.Candidates = 0, q.Candidates[:1]
	var clock atomic.Int64
	clock.Store(now - 10)
	enhancementLearningIngest(t, learner, lease, q, &clock, "native:window-1", q.OriginalCandidateIdentity, "two_way", "")
	key, ok := p.key(lease, q, now)
	if !ok {
		t.Fatal("no matching target key")
	}
	first := p.cache.view.Load().entries[key]
	response := seed.responseStarts[0]
	response.ElapsedMS, response.ShortExchangeMS = 300, 600
	first.responseStarts = []runtimeScopedResponseStart{response}
	check := func(want uint16) {
		t.Helper()
		p.cache.view.Store(&runtimeEnhancementTargetLearningView{observedAt: now, entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: first}})
		if got := learner.CandidateWindow(lease, hint, 3, nil); got != want {
			t.Fatalf("window %d, want %d", got, want)
		}
	}
	check(2)
	first.responseStarts[0].ElapsedMS, first.responseStarts[0].ShortExchangeMS = 70, 120
	check(1)
	first.responseStarts[0].ShortExchangeMS = 550
	check(2)
	first.shortOffer = &runtimeShortExplorationOffer{issued: now - 2, until: now + 1}
	check(1)
	first.shortOffer.until = now
	check(2)
	first.transferAuthenticated = true
	first.transfer = &runtimeScopedTransferState{Decision: runtimeTransferDecision{ValidUntilUnixMS: now + 1}}
	check(1)
	first.transfer.Decision.ValidUntilUnixMS = now
	check(2)
	*lease.private.binding.Permissions.DirectToProxy = false
	check(1)
	*lease.private.binding.Permissions.DirectToProxy = true
	p.collection.private.catalog.NativeRules[0].ResolutionKind = routing.RuleResolutionConcreteRule
	check(1)
}

func TestBackupWindowsUseCurrentHealthyTimingAndBoundedCoverage(t *testing.T) {
	_, seed, _, input := directShortFixture(t)
	now := input.ObservedAtUnixMS
	window := func(delay uint32) runtimeEnhancementTargetLearningEntry {
		e := seed
		e.candidates = slices.Clone(seed.candidates)
		second := e.candidates[1]
		second.Identity = strings.Replace(second.Identity, strings.Repeat("b", 32), strings.Repeat("c", 32), 1)
		e.candidates = append(e.candidates, second)
		sample := seed.responseStarts[0]
		sample.CandidateIdentity = e.candidates[1].Identity
		sample.ElapsedMS, sample.ShortExchangeMS = delay/2, delay
		e.responseStarts = []runtimeScopedResponseStart{sample}
		e.tlsComparedAt[2] = now - 2
		return e
	}
	a, b := window(410), window(180)
	check := func(live, want uint16) {
		t.Helper()
		w := scopedBackupWindows{first: 1}
		w.observe(1, &a, scopedWindowHealth{live: 3}, now)
		w.observe(2, &b, scopedWindowHealth{live: live}, now)
		if got := w.choose(0); got != want {
			t.Fatalf("window %d, want %d", got, want)
		}
	}
	check(3, 2)
	b.tlsComparedAt[1] = now
	check(1, 1) // A losing handshake cannot supply a speed advantage.
	b.responseStarts[0].chain = runtimeScopedNativeChainCapture{}
	check(3, 1)
	b = window(180)
	a.tlsComparedAt[2] = now - shortSlowRetryMS
	check(3, 1) // A stale race no longer covers an unseen member.
	a.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 1, Reserved: []uint16{0, 0, 1}}
	check(3, 2)
	a.shortBudget = nil
	w := scopedBackupWindows{first: 1}
	w.observe(1, &a, scopedWindowHealth{live: 3, unavailable: 4}, now)
	w.observe(2, &b, scopedWindowHealth{live: 3}, now)
	if w.choose(0) != 2 {
		t.Fatal("a known unavailable member kept taking priority over the fastest window")
	}
	// An odd number of proxies leaves a final window with one backup.
	b.candidates = b.candidates[:2]
	b.responseStarts = nil
	b.lastTLSHelloRace = &RuntimeEnhancementTLSHelloRace{ObservedAtUnixMS: now}
	a.tlsComparedAt[2] = now
	check(1, 1)
}
