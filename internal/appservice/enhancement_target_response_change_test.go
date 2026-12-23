package appservice

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// These are detached, already authenticated samples for the timing reducer.
// The transport tests separately drive real I/O and the complete grant path.
func shortChangeSamples(t *testing.T, name string, start int64, waits ...uint32) []runtimeScopedResponseStart {
	t.Helper()
	capture, ok := scopedNativeChainCapture(scopedChainCustodyForTest(name, 1))
	if !ok {
		t.Fatal("missing controlled chain")
	}
	var out []runtimeScopedResponseStart
	for i, wait := range waits {
		at := start + int64(i)*500
		out = append(out, runtimeScopedResponseStart{
			AttemptID: fmt.Sprintf("%s-%d", name, at), CandidateIdentity: name, StartedAtUnixMS: at, ObservedAtUnixMS: at + int64(wait), ValidUntilUnixMS: at + 90_000, ElapsedMS: wait, chain: capture,
		})
	}
	return out
}

func TestShortResponseChangeRequiresIndependentMeasurements(t *testing.T) {
	for _, tt := range []struct {
		name   string
		waits  []uint32
		active int
		slower bool
	}{
		{"one spike", []uint32{12, 15, 13, 240, 19, 21}, 6, false},
		{"two spikes", []uint32{12, 15, 13, 14, 240, 245}, 6, false},
		{"relative jitter", []uint32{6, 5, 7, 18, 20, 22}, 6, false},
		{"insufficient ratio", []uint32{160, 162, 160, 300, 295, 299}, 6, false},
		{"slower", []uint32{12, 15, 13, 240, 220, 243}, 3, true},
		{"still slow", []uint32{12, 15, 13, 240, 220, 243, 201, 211}, 5, true},
		{"recovered", []uint32{12, 15, 13, 240, 220, 243, 16}, 4, false},
		{"faster", []uint32{220, 230, 244, 221, 17, 20, 14}, 3, false},
		{"reversed twice", []uint32{12, 15, 13, 240, 220, 243, 14, 17, 16}, 3, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := shortChangeSamples(t, "US", 80_000, tt.waits...)
			slices.Reverse(s)
			got, slow := responseRegime(s)
			if len(got) != tt.active || slow != tt.slower {
				t.Fatalf("active=%d slower=%t", len(got), slow)
			}
		})
	}
	parallel := shortChangeSamples(t, "US", 80_000, 10, 10, 10, 240, 240, 240)
	parallel[4].StartedAtUnixMS = parallel[3].StartedAtUnixMS
	if current, slow := responseRegime(parallel); slow || len(current) != 6 {
		t.Fatal("one overlapping burst changed the comparison")
	}
}

func shortRecheckFixture(t *testing.T) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	p, e, f, x := shortExplorationFixture(t)
	now := x.ObservedAtUnixMS
	e.responseStarts = shortChangeSamples(t, "US", now-2800, 14, 15, 16, 245, 230, 232)
	x.AttemptID = e.responseStarts[5].AttemptID
	f.facts.StartedAtUnixMS = e.responseStarts[5].StartedAtUnixMS
	e.responseStarts = append(e.responseStarts, shortChangeSamples(t, "DIRECT", now-6000, 200, 230, 220)...)
	e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 7000, Reserved: []uint16{0, 0, 3}}
	e.nativeAuthenticated = true
	return p, e, f, x
}

func TestShortRecheckClaimsOnceAndNeverRefillsAfterReload(t *testing.T) {
	p, e, f, x := shortRecheckFixture(t)
	now := x.ObservedAtUnixMS
	initial := e.shortBudget
	got := p.stageShortExploration(e, f, x, now, nil)
	o := got.shortOffer
	if o == nil || o.recheck == nil || o.candidate != "DIRECT" || got.shortBudget.Rechecks != 1 || initial.Rechecks != 0 || !slices.Equal(got.shortBudget.Reserved, initial.Reserved) {
		t.Fatal("missing single branch recheck or changed an existing allowance")
	}
	key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
	v := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: got}}
	p.cache.view.Store(v)
	take := func() *runtimeShortExplorationOffer {
		return p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+1)
	}
	var won atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			if take() == o {
				won.Add(1)
			}
		})
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatalf("claimed %d times", won.Load())
	}
	stored := runtimeEnhancementTargetCacheStateFromView(v)
	loaded := newRuntimeEnhancementTargetLearningStore(stored).view.Load().entries[key]
	if loaded.shortBudget.Rechecks != 1 || loaded.shortOffer != nil {
		t.Fatal("restore removed debit or recreated a live offer")
	}
	got.shortOffer = nil
	if next := p.stageShortExploration(got, f, x, now+10, nil); next.shortOffer != nil && next.shortOffer.recheck != nil {
		t.Fatal("missing result created more credit")
	}
}

func TestShortRecheckWithdrawsOnChangedFacts(t *testing.T) {
	for _, kind := range []string{"recovery", "new alternative", "revoke", "expiry", "rule", "transfer", "exhausted", "failure", "old samples", "parallel"} {
		t.Run(kind, func(t *testing.T) {
			p, e, f, x := shortRecheckFixture(t)
			now := x.ObservedAtUnixMS
			switch kind {
			case "exhausted":
				e.shortBudget.Rechecks = shortExplorationSamples
			case "rule":
				p.collection.private.catalog.NativeRules[0].ResolutionKind = routing.RuleResolutionConcreteRule
			case "failure":
				x.CloseFailed = true
			case "old samples":
				e.responseStarts[0].ValidUntilUnixMS = now
			case "parallel":
				e.responseStarts[4].StartedAtUnixMS = e.responseStarts[3].StartedAtUnixMS
			}
			e = p.stageShortExploration(e, f, x, now, nil)
			switch kind {
			case "recovery", "new alternative", "revoke", "expiry", "transfer":
				if e.shortOffer == nil || e.shortOffer.recheck == nil {
					t.Fatal("setup failed")
				}
				switch kind {
				case "recovery":
					e.responseStarts = append(e.responseStarts, shortChangeSamples(t, "US", now+1, 15)...)
				case "new alternative":
					e.responseStarts = append(e.responseStarts, shortChangeSamples(t, "DIRECT", now+1, 150)...)
				case "revoke":
					no := false
					f.lease.private.binding.Permissions.ProxyToDirect = &no
				case "expiry":
					now = e.shortOffer.until
				case "transfer":
					e.transfer = &runtimeScopedTransferState{}
					e.transfer.Decision.ValidUntilUnixMS = now + 2_000
				}
				key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
				p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
				if p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+500) != nil {
					t.Fatal("accepted stale comparison")
				}
			default:
				if e.shortOffer != nil && e.shortOffer.recheck != nil {
					t.Fatal("invalid slowdown created a recheck")
				}
			}
		})
	}
}

func TestShortRecheckConfirmationIsBoundToTheSameObservedChange(t *testing.T) {
	for _, scenario := range []string{"quick", "ordinary reply", "slow", "missing", "another branch", "retry"} {
		t.Run(scenario, func(t *testing.T) {
			p, e, f, x := shortRecheckFixture(t)
			now := x.ObservedAtUnixMS
			x.Query.Target.DNSValidUntilUnixMS = now + 7000
			e = p.stageShortExploration(e, f, x, now, nil)
			if e.shortOffer == nil || e.shortOffer.recheck == nil || e.shortOffer.until != now+7000 {
				t.Fatal("first comparison lost the DNS bound")
			}
			start := e.shortBudget.StartedUnixMS
			if scenario == "retry" {
				pending := e.shortOffer
				f.shortRetry = &runtimeShortExplorationRetry{offer: pending, budget: e.shortBudget}
				e.shortOffer = nil
				next := p.stageShortExploration(e, f, x, now+1, nil)
				if next.shortOffer != pending || next.shortBudget != e.shortBudget || next.shortBudget.Rechecks != 1 {
					t.Fatal("retry bought another opportunity or dropped the live offer")
				}
				e.responseStarts = append(e.responseStarts, shortChangeSamples(t, "US", now+10, 14)...)
				if p.stageShortExploration(e, f, x, now+100, nil).shortOffer != nil {
					t.Fatal("withdrawn retry ignored recovery")
				}
				return
			}
			for turn := 1; turn <= shortExplorationSamples; turn++ {
				prev := e.shortOffer
				if prev == nil || prev.recheck == nil || prev.candidate != "DIRECT" {
					t.Fatal("confirmation moved to a different branch")
				}
				prev.claimedAt.Store(now + 1)
				attempt := fmt.Sprintf("DIRECT-%d", now+2)
				e.observeShortAttempt(shortAttemptReceipt{offer: prev}, shortAttemptFacts(prev, attempt, "transport_closed", now+350))
				if scenario != "missing" {
					wait := uint32(19)
					if scenario == "slow" {
						wait = 215
					}
					name := "DIRECT"
					if scenario == "another branch" {
						name = "HK"
					}
					trial := shortChangeSamples(t, name, now+2, wait)[0]
					trial.explored = scenario != "ordinary reply"
					e.responseStarts = append(e.responseStarts, trial)
				}
				next := shortChangeSamples(t, "US", now+450, 235)[0]
				e.responseStarts = append(e.responseStarts, next)
				now += 850
				f.facts.StartedAtUnixMS = next.StartedAtUnixMS
				x.AttemptID, x.ObservedAtUnixMS = next.AttemptID, now
				e = p.stageShortExploration(e, f, x, now, nil)
				if e.shortBudget.StartedUnixMS != start || e.shortBudget.Reserved[2] != 3 {
					t.Fatal("changed the original allowance")
				}
				if scenario != "quick" || turn == shortExplorationSamples {
					if e.shortBudget.Rechecks != 1 || prev.recheck.attempts != uint16(turn) || e.shortOffer != nil && e.shortOffer != prev && e.shortOffer.recheck != nil {
						t.Fatalf("extra confirmation after %d measurements", turn)
					}
					return
				}
				if e.shortBudget.Rechecks != 1 || e.shortOffer == nil || e.shortOffer.recheck == nil || e.shortOffer.recheck.attempts != uint16(turn+1) || e.shortOffer == prev || e.shortOffer.until != prev.until {
					t.Fatal("fresh comparison was not confirmed under the original deadline")
				}
			}
		})
	}
}

func TestShortSamplingOrderRespectsMeasuredAdvantage(t *testing.T) {
	direct := routing.ScopedNativeRankCandidate{Direction: "direct"}
	relay := routing.ScopedNativeRankCandidate{Direction: "proxy"}
	classify := func(c routing.ScopedNativeRankCandidate, samples []runtimeScopedResponseStart, primary uint32, review bool) explorationChoice {
		plan := shortCoverage{primary: runtimeScopedResponseStart{ElapsedMS: primary}, reviewGroup: review}
		return plan.sampleOrder(c, samples)
	}
	priority := func(c routing.ScopedNativeRankCandidate, wait ...uint32) int {
		return classify(c, shortChangeSamples(t, "peer", 80_000, wait...), 220, true).priority
	}
	if priority(direct) <= priority(relay, 25) || priority(relay, 25) <= priority(relay) || priority(relay) <= priority(direct, 260) {
		t.Fatal("must measure the untried direction, confirm a clear lead, and prefer an unseen sibling to a repeated loss")
	}
	if classify(relay, shortChangeSamples(t, "peer", 80_000, 31), 22, false).space ||
		!classify(relay, shortChangeSamples(t, "peer", 80_000, 247), 22, false).space ||
		classify(direct, nil, 22, false).space {
		t.Fatal("spacing changed a competitive or first direct measurement")
	}
}

func TestShortRecheckReturnIsRestrictedToTheOriginalAndItsGrantedPeer(t *testing.T) {
	p, e, f, x := shortRecheckFixture(t)
	no := false
	f.lease.private.binding.Permissions.WithinOriginalGroup = &no
	q := x.Query
	if !f.lease.private.binding.allowsRecheck(q, "DIRECT", q.Candidates[0]) ||
		f.lease.private.binding.allowsRecheck(q, "DIRECT", q.Candidates[1]) ||
		f.lease.private.binding.allowsRecheck(q, "HK", q.Candidates[0]) ||
		f.lease.private.binding.allowsRecheck(q, "unknown", q.Candidates[0]) ||
		f.lease.private.binding.allowsRecheck(q, "DIRECT", routing.ScopedNativeRankCandidate{Identity: "US", Direction: "direct"}) {
		t.Fatal("return must bind the exact original and an explicitly permitted source")
	}
	now := x.ObservedAtUnixMS
	// Swap controlled recent and old samples. Only the original proxy and
	// DIRECT are allowed to participate in this two-direction comparison.
	for i, s := range e.responseStarts {
		if s.CandidateIdentity == "US" {
			e.responseStarts[i].CandidateIdentity = "DIRECT"
		} else {
			e.responseStarts[i].CandidateIdentity = "US"
		}
		e.responseStarts[i].chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest(e.responseStarts[i].CandidateIdentity, 1))
	}
	x.CandidateIdentity = "DIRECT"
	x.Selection.SelectedCandidateIdentity = "DIRECT"
	e.shortBudget.Reserved = []uint16{0, 0, 2}
	offer := p.stageShortExploration(e, f, x, now, nil).shortOffer
	if offer == nil || offer.recheck == nil || offer.candidate != "US" {
		t.Fatal("lost return to the original proxy")
	}
	f.lease.private.binding.Permissions.ProxyToDirect = &no
	if next := p.stageShortExploration(e, f, x, now, nil); next.shortOffer != nil {
		t.Fatal("revocation must stop even a return comparison")
	}
}

func TestShortRecheckDoesNotUseUnrelatedProxyRoot(t *testing.T) {
	p, e, f, x := shortRecheckFixture(t)
	now := x.ObservedAtUnixMS
	e = p.stageShortExploration(e, f, x, now, nil)
	if e.shortOffer == nil || e.shortOffer.recheck == nil {
		t.Fatal("setup failed")
	}
	key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
	if p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"HK"}, RuntimeEnhancementTargetHealth{}, now) != nil {
		t.Fatal("the primary no longer belongs to this group")
	}
}

func TestResponseRegimeCountsRoundsNotConcurrentConnections(t *testing.T) {
	var seq []runtimeScopedResponseStart
	for i, wait := range []uint32{35, 30, 32, 240, 220, 245} {
		for j := 0; j < 2; j++ {
			seq = append(seq, shortChangeSamples(t, "via", 80000+int64(i*500+j*5), wait+uint32(j))[0])
		}
	}
	slices.Reverse(seq)
	got, slowed := responseRegime(slices.Clone(seq))
	if !slowed || len(got) != 6 {
		t.Fatalf("lost repeated slowdown among parallel replies: n=%d slow=%t", len(got), slowed)
	}
	mixed := slices.Clone(seq)
	mixed[1].ElapsedMS = 34
	mixed[1].ObservedAtUnixMS = mixed[1].StartedAtUnixMS + 34
	if _, slowed = responseRegime(mixed); slowed {
		t.Fatal("a conflicting parallel response was ignored")
	}
	for i := range seq {
		seq[i].StartedAtUnixMS = 1000 + int64(i/6)*1000
		seq[i].ObservedAtUnixMS = seq[i].StartedAtUnixMS + int64(seq[i].ElapsedMS)
	}
	if reduced, slowed := responseRegime(seq); slowed || len(reduced) != len(seq) {
		t.Fatal("two bursts manufactured a change")
	}
}

func steadyReviewFixture(t *testing.T, originalDirect bool) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome, string) {
	t.Helper()
	build := shortExplorationFixture
	if originalDirect {
		build = directShortFixture
	}
	p, e, f, x := build(t)
	now := x.ObservedAtUnixMS
	primary := x.Query.OriginalCandidateIdentity
	peer := x.Query.Candidates[len(x.Query.Candidates)-1].Identity
	x.CandidateIdentity = primary
	x.Selection.SelectedCandidateIdentity = primary
	e.responseStarts = shortChangeSamples(t, primary, now-4500, 160, 155, 162, 155, 165, 166, 162, 149, 150)
	last := e.responseStarts[len(e.responseStarts)-1]
	f.facts.StartedAtUnixMS = last.StartedAtUnixMS
	x.AttemptID = last.AttemptID
	e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 8500, Reserved: make([]uint16, len(e.candidates))}
	for i, c := range e.candidates {
		if c.Identity == primary {
			continue
		}
		wait := uint32(220)
		if c.Identity == peer {
			wait = 310
		}
		e.responseStarts = append(e.responseStarts, shortChangeSamples(t, c.Identity, now-6800, wait, wait, wait)...)
		e.shortBudget.Reserved[i] = 3
	}
	e.nativeAuthenticated = true
	return p, e, f, x, peer
}

func TestSteadyComparisonSpendsOnlyAfterCoverageAndIndependentDemand(t *testing.T) {
	for _, kind := range []string{"direct", "proxy", "unmeasured", "overlap", "fast", "recent", "partial", "busy", "spent", "outlier", "stale", "paused"} {
		t.Run(kind, func(t *testing.T) {
			p, e, f, x, peer := steadyReviewFixture(t, kind == "proxy")
			now := x.ObservedAtUnixMS
			switch kind {
			case "unmeasured":
				e.shortBudget.Reserved[1] = 0
				e.responseStarts = slices.Delete(e.responseStarts, 9, 12)
			case "overlap":
				for i := 0; i < 9; i++ {
					e.responseStarts[i].StartedAtUnixMS = now - 500
				}
			case "fast":
				e.responseStarts[5].ElapsedMS = 35
			case "recent":
				e.shortAttempt.at = now - 500
			case "partial":
				e.responseStarts = e.responseStarts[1:]
			case "busy":
				e.bulkActivity = &scopedBulkActivity{at: now - 50, until: now + 1000}
			case "spent":
				e.shortBudget.Rechecks = 1
			case "outlier":
				for i := 9; i < len(e.responseStarts); i++ {
					e.responseStarts[i].ElapsedMS = 2000
				}
			case "stale":
				for i := 9; i < len(e.responseStarts); i++ {
					e.responseStarts[i].ValidUntilUnixMS = now
				}
			case "paused":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			}
			next := p.stageShortExploration(e, f, x, now, nil)
			o := next.shortOffer
			switch kind {
			case "direct", "proxy":
				if o == nil || o.recheck == nil || !o.recheck.steady || o.candidate != peer || next.shortBudget.Rechecks != 1 || e.shortBudget.Rechecks != 0 {
					t.Fatalf("no independent review of the authorized opposite direction: offer=%v", o)
				}
				if !o.recheck.current(next, peer, now) {
					t.Fatal("fresh offer rejected")
				}
				next.responseStarts = append(next.responseStarts, shortChangeSamples(t, x.CandidateIdentity, now+2, 14)...)
				if o.recheck.current(next, peer, now+100) {
					t.Fatal("retained a steady review after a prompt reply")
				}
			case "unmeasured":
				if o == nil || o.recheck != nil || o.candidate != x.Query.Candidates[1].Identity || next.shortBudget.Rechecks != 0 {
					t.Fatal("stale peer displaced initial coverage")
				}
			default:
				if o != nil && o.recheck != nil {
					t.Fatal("reopened a comparison without sufficient evidence")
				}
			}
		})
	}
}

func TestSteadyRecheckUsesRealTerminalAndOriginalHorizon(t *testing.T) {
	for _, kind := range []string{"win", "unrelated", "noAdvantage", "expired", "other-socket", "not-settled"} {
		t.Run(kind, func(t *testing.T) {
			p, e, f, x, peer := steadyReviewFixture(t, false)
			now := x.ObservedAtUnixMS
			x.Query.Target.DNSValidUntilUnixMS = now + 6000
			e = p.stageShortExploration(e, f, x, now, nil)
			if e.shortOffer == nil || e.shortOffer.until != now+6000 {
				t.Fatal("missing first offer or DNS horizon")
			}
			bound := e.shortOffer.until
			for n := 1; n <= shortExplorationSamples; n++ {
				o := e.shortOffer
				if o == nil || o.recheck == nil || !o.claim(t.Context(), now+1) {
					t.Fatal("missing claimed comparison", n)
				}
				wait := uint32(25)
				if kind == "noAdvantage" {
					wait = 111
				}
				trial := shortChangeSamples(t, peer, now+5, wait)[0]
				trial.explored = kind != "unrelated"
				e.responseStarts = append(e.responseStarts, trial)
				id := trial.AttemptID
				if kind == "other-socket" {
					id = "other"
				}
				stage := "transport_closed"
				if kind == "not-settled" {
					stage = "transport_progress"
				}
				e.observeShortAttempt(shortAttemptReceipt{offer: o}, shortAttemptFacts(o, id, stage, now+130))
				current := shortChangeSamples(t, x.CandidateIdentity, now+400, 155)[0]
				e.responseStarts = append(e.responseStarts, current)
				now += 800
				f.facts.StartedAtUnixMS = current.StartedAtUnixMS
				x.AttemptID, x.ObservedAtUnixMS = current.AttemptID, now
				if kind == "expired" {
					now = bound
				}
				e = p.stageShortExploration(e, f, x, now, nil)
				if kind != "win" || n == shortExplorationSamples {
					if e.shortBudget.Rechecks != 1 || o.recheck.attempts != uint16(n) || e.shortOffer != o {
						t.Fatal("extended a spent, missing or inconclusive review", n)
					}
					return
				}
				if e.shortOffer == nil || e.shortOffer.until != bound || e.shortOffer.candidate != peer || e.shortOffer.recheck.since != o.recheck.since {
					t.Fatal("moved a confirmation to a fresh window, path or deadline")
				}
			}
		})
	}
}

func TestRecoveryNeedsIndependentRepliesAndARecentLargeLead(t *testing.T) {
	for _, kind := range []string{"one", "two", "third", "ordinary", "stale", "same round", "too small", "fast before", "primary quick", "expired", "future"} {
		t.Run(kind, func(t *testing.T) {
			v := shortChangeSamples(t, "peer", 1000, 305, 330, 22)
			v[2].explored = true
			now, active, n := int64(3000), uint32(71), uint16(1)
			switch kind {
			case "two", "third":
				a := shortChangeSamples(t, "peer", 2500, 24)[0]
				a.explored = true
				v = append(v, a)
				n = 2
				if kind == "third" {
					n = 3
				}
			case "ordinary":
				v[2].explored = false
			case "stale":
				now = v[2].ObservedAtUnixMS + responseComparisonTTLMS
			case "same round":
				v[1].StartedAtUnixMS = v[0].StartedAtUnixMS
			case "too small":
				active = 44
			case "fast before":
				v[0].ElapsedMS = 70
			case "primary quick":
				active = 26
			case "expired":
				v[1].ValidUntilUnixMS = now
			case "future":
				v[2].ObservedAtUnixMS = now + 1
			}
			want := int64(0)
			if kind == "one" || kind == "two" {
				want = v[2].ObservedAtUnixMS + responseComparisonTTLMS
			}
			slices.Reverse(v)
			if got := recoveryDeadline(v, n, active, now); got != want {
				t.Fatal(got, want)
			}
		})
	}
}
func TestRecoveryFollowsOnlyTheActualShortTrialInBothDirections(t *testing.T) {
	for _, kind := range []string{"direct", "proxy", "no terminal", "different socket", "failed", "later regression", "bulk", "withdrawn"} {
		t.Run(kind, func(t *testing.T) {
			p, e, f, x, peer := steadyReviewFixture(t, kind == "proxy")
			now := x.ObservedAtUnixMS
			for i := 0; i < 9; i++ {
				a := &e.responseStarts[i]
				a.ElapsedMS = 70
				a.ObservedAtUnixMS = a.StartedAtUnixMS + 70
			}
			// Preserve the actual scope and the three paid ordinary samples, two
			// independently slow visits and a recent, much quicker third one.
			e.responseStarts = slices.DeleteFunc(e.responseStarts, func(s runtimeScopedResponseStart) bool { return s.CandidateIdentity == peer })
			e.responseStarts = append(e.responseStarts, shortChangeSamples(t, peer, now-6800, 315, 320)...)
			e.shortOffer = &runtimeShortExplorationOffer{issued: now - 1400, until: now + 60000, original: x.Query.OriginalCandidateIdentity, candidate: peer}
			for i := 0; i < 3; i++ {
				o := e.shortOffer
				if !o.claim(t.Context(), now-400) {
					t.Fatal("claim", i)
				}
				wait := uint32(23)
				if i == 1 && kind == "later regression" {
					wait = 240
				}
				trial := shortChangeSamples(t, peer, now-390, wait)[0]
				trial.explored = true
				e.responseStarts = append(e.responseStarts, trial)
				id, stage := trial.AttemptID, "transport_closed"
				if kind == "different socket" {
					id = "different"
				}
				if kind == "no terminal" {
					stage = "transport_progress"
				}
				closed := shortAttemptFacts(o, id, stage, now-110)
				closed.Windows = slices.Clone(x.Windows)
				closed.CloseFailed = kind == "failed"
				closed.ClosedBulkProgress = kind == "bulk"
				e.observeShortAttempt(shortAttemptReceipt{offer: o}, closed)
				if kind == "withdrawn" {
					f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
				}
				current := shortChangeSamples(t, x.CandidateIdentity, now-100, 70)[0]
				e.responseStarts = append(e.responseStarts, current)
				x.ObservedAtUnixMS, x.AttemptID = now, current.AttemptID
				f.facts.StartedAtUnixMS = current.StartedAtUnixMS
				next := p.stageShortExploration(e, f, x, now, nil)
				if kind != "direct" && kind != "proxy" && !(kind == "later regression" && i == 0) || i == 2 {
					if next.shortOffer != o || next.shortBudget.Rechecks != min(1, uint16(i)) || i > 0 && o.recheck.attempts != uint16(i) {
						t.Fatal("unexpected extra comparison", i)
					}
					return
				}
				if next.shortOffer == nil || next.shortOffer == o || next.shortOffer.candidate != peer || next.shortOffer.recheck == nil || next.shortOffer.recheck.recovery != uint16(i+1) || next.shortBudget.Rechecks != 1 || next.shortOffer.recheck.attempts != uint16(i+1) || !next.shortOffer.recheck.current(next, peer, now) {
					t.Fatal("confirmation lost the original path", i, next.shortBudget)
				}
				if i == 1 && next.shortOffer.until != o.until {
					t.Fatal("confirmation renewed its deadline")
				}
				e = next
				now += 800
			}
		})
	}
}
