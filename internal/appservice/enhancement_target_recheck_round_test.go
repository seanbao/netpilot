package appservice

import (
	"slices"
	"testing"
)

// Ordinary attempts, not the order of the candidate array or an elapsed
// wall clock, must justify the next comparison. Previously a single paid
// visit locked every remaining comparison to the discarded primary.
func TestRecheckAfterServingPathChanges(t *testing.T) {
	for _, scenario := range []string{"fresh", "expired_previous", "same_burst", "one_way", "unsettled", "revoked", "changed_attempt", "fast", "spent", "lost_view", "two_paths"} {
		t.Run(scenario, func(t *testing.T) {
			p, e, f, x, peer := steadyReviewFixture(t, false)
			start := x.ObservedAtUnixMS
			e = p.stageShortExploration(e, f, x, start, nil)
			first := e.shortOffer
			if first == nil || first.recheck == nil || first.candidate != peer || !first.claim(t.Context(), start+1) {
				t.Fatal("first comparison")
			}
			facts := shortAttemptFacts(first, "visit", "transport_closed", start+310)
			facts.Windows = slices.Clone(x.Windows)
			switch scenario {
			case "one_way":
				facts.Windows[0].DownloadEndBytes = 0
			case "unsettled":
				facts.Kind = "transport_progress"
			case "changed_attempt":
				facts.CandidateIdentity = x.CandidateIdentity
			case "revoked":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "spent":
				e.shortBudget.Rechecks = shortExplorationSamples
			case "lost_view":
				e.shortOffer = nil
			}
			e.observeShortAttempt(shortAttemptReceipt{offer: first}, facts)
			begin := start + 1000
			if scenario == "expired_previous" {
				begin = first.until + 1
			}
			// All nine newer ordinary replies belong to the new serving path.
			other := x.Query.Candidates[1].Identity
			active := shortChangeSamples(t, peer, begin, 138, 138, 138, 137, 138, 138, 140, 138, 138)
			switch scenario {
			case "same_burst":
				for i := range active {
					active[i].StartedAtUnixMS = begin
					active[i].ObservedAtUnixMS = begin + 138
				}
			case "fast":
				active[0].ElapsedMS = 20
			case "two_paths": // the third peer is no longer cheap enough to revisit
				for i := range e.responseStarts {
					if e.responseStarts[i].CandidateIdentity == other {
						e.responseStarts[i].ElapsedMS = 2000
					}
				}
			}
			e.responseStarts = append(e.responseStarts, active...)
			now := begin + 4600
			last := active[len(active)-1]
			x.CandidateIdentity, x.Selection.SelectedCandidateIdentity = peer, peer
			x.ObservedAtUnixMS, x.AttemptID = now, last.AttemptID
			f.facts.StartedAtUnixMS = last.StartedAtUnixMS
			next := p.stageShortExploration(e, f, x, now, nil)
			o := next.shortOffer
			switch scenario {
			case "fresh", "expired_previous", "two_paths":
				want := other
				if scenario == "two_paths" {
					want = first.recheck.primary
				}
				if o == nil || o == first || o.recheck == nil || o.recheck.attempts != 1 || o.recheck.primary != peer || o.candidate != want || !o.recheck.current(next, want, now) {
					t.Fatalf("missing independent comparison %s, have %+v", want, o)
				}
				if next.shortBudget.Rechecks != 2 || e.shortBudget.Rechecks != 1 || next.shortBudget.StartedUnixMS != e.shortBudget.StartedUnixMS || !slices.Equal(next.shortBudget.Reserved, e.shortBudget.Reserved) {
					t.Fatal("budget was reset or mutated")
				}
			default:
				if o != nil && o != first && o.recheck != nil {
					t.Fatalf("unearned comparison: %+v", o)
				}
			}
		})
	}
}

func TestRecheckDoesNotReopenAReviewedPrimary(t *testing.T) {
	_, e, _, x, peer := steadyReviewFixture(t, false)
	q, now := x.Query, x.ObservedAtUnixMS
	b := e.shortBudget
	last := &runtimeShortExplorationOffer{original: q.OriginalCandidateIdentity, candidate: peer, issued: now - 2400, until: now - 1400, recheck: &shortRecheck{primary: peer, attempts: 1, primaries: 5}}
	last.claimedAt.Store(now - 2399)
	e.shortOffer = last
	e.shortAttempt = shortAttemptState{offer: last, at: now - 2050, answered: true, terminal: true}
	b.Rechecks = 2
	demand := responseReview{steady: true, fastest: 170, since: now - 1600, until: now + 1000}
	if _, ok := e.recheckRound(q, q.Candidates[0].Identity, demand, b, now); ok {
		t.Fatal("revisited spent primary")
	}
	if _, ok := e.recheckRound(q, q.Candidates[1].Identity, demand, b, now); !ok {
		t.Fatal("fresh primary lost last opportunity")
	}
	b.Rechecks = 3
	if _, ok := e.recheckRound(q, q.Candidates[1].Identity, demand, b, now); ok {
		t.Fatal("exceeded target budget")
	}
}

// A queued confirmation must satisfy both independently active paths,
// even if the route preferred by Rank has changed since the first trial.
func TestRecheckConfirmationDuringHandoverOnlyTightensTheProof(t *testing.T) {
	p, e, f, x, peer := steadyReviewFixture(t, false)
	at := x.ObservedAtUnixMS
	e = p.stageShortExploration(e, f, x, at, nil)
	first := e.shortOffer
	if first == nil || first.recheck == nil || first.candidate != peer || !first.claim(t.Context(), at+1) {
		t.Fatal("first comparison")
	}
	fresh := shortChangeSamples(t, peer, at+10, 46)[0]
	fresh.explored = true
	e.responseStarts = append(e.responseStarts, fresh)
	completed := shortAttemptFacts(first, fresh.AttemptID, "transport_closed", at+100)
	completed.Windows = slices.Clone(x.Windows)
	e.observeShortAttempt(shortAttemptReceipt{offer: first}, completed)
	path := x.Query.Candidates[1].Identity
	active := shortChangeSamples(t, path, at+200, 180, 181, 185, 170, 172, 179, 174, 173, 169)
	e.responseStarts = append(e.responseStarts, active...)
	last := active[len(active)-1]
	x.AttemptID, x.CandidateIdentity, x.Selection.SelectedCandidateIdentity = last.AttemptID, path, path
	now := at + 5000
	x.ObservedAtUnixMS = now
	f.facts.StartedAtUnixMS = last.StartedAtUnixMS
	next := p.stageShortExploration(e, f, x, now, nil)
	o := next.shortOffer
	if o == nil || o == first || o.candidate != peer || o.recheck == nil || o.recheck.serving[0] != path || o.recheck.primary != first.recheck.primary || o.recheck.since != first.recheck.since ||
		o.recheck.attempts != 2 || o.until != first.until || next.shortBudget != e.shortBudget || !o.recheck.current(next, peer, now) {
		t.Fatalf("did not retain original comparison with additional veto: %+v", o)
	}
	if first.recheck.attempts != 1 || first.recheck.serving[0] != "" {
		t.Fatal("mutated previous published offer")
	}
	for _, id := range []string{o.recheck.primary, o.recheck.serving[0]} {
		more := next
		more.responseStarts = append(slices.Clone(next.responseStarts), shortChangeSamples(t, id, now+100, 115)...)
		// 115 ms is still above the prompt threshold but no longer offers
		// the required 80 ms saving over a 46 ms alternative.
		if o.recheck.current(more, peer, now+300) {
			t.Fatalf("%s recovery failed to veto", id)
		}
	}
	f.shortRetry = &runtimeShortExplorationRetry{offer: o, budget: next.shortBudget}
	next.shortOffer = nil
	retry := p.stageShortExploration(next, f, x, now+5, nil)
	if retry.shortOffer != o || retry.shortBudget != next.shortBudget {
		t.Fatal("persistence retry changed paid round")
	}
}

// Same probe size on every candidate; the handshake itself stays cheap.
func payloadRounds(t *testing.T, id string, start int64, waits ...uint32) []runtimeScopedResponseStart {
	t.Helper()
	r := shortChangeSamples(t, id, start, waits...)
	for i := range r {
		r[i].PayloadMS = r[i].ElapsedMS
		r[i].ElapsedMS = 5
		r[i].InitialDataMS = 10
		r[i].ObservedAtUnixMS = r[i].StartedAtUnixMS + 5
	}
	return r
}

func stagePayloadSample(t *testing.T, p *runtimeEnhancementTargetLearner, e runtimeEnhancementTargetLearningEntry, f *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, s runtimeScopedResponseStart, at int64) runtimeEnhancementTargetLearningEntry {
	t.Helper()
	x.AttemptID, x.CandidateIdentity = s.AttemptID, s.CandidateIdentity
	x.UploadBytes, x.DownloadBytes = 200, 1<<20
	x.ObservedAtUnixMS, x.ObservedUnixNS = at, at*1_000_000
	x.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, Terminal: true, UploadEndBytes: 200, DownloadEndBytes: 1 << 20}}
	x.Selection = &RuntimeEnhancementTargetSelectionFacts{RankBasis: "highest_weighted_score", ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: s.CandidateIdentity}
	f.facts.StartedAtUnixMS = s.StartedAtUnixMS
	return p.stageShortExploration(e, f, x, at, nil)
}

func payPayloadVisit(t *testing.T, e *runtimeEnhancementTargetLearningEntry, at int64, wait uint32, clean bool) {
	t.Helper()
	o := e.shortOffer
	if o == nil || !o.claim(t.Context(), at) {
		t.Fatal("visit not claimable")
	}
	s := payloadRounds(t, o.candidate, at, wait)[0]
	s.explored = true
	e.responseStarts = append(e.responseStarts, s)
	facts := shortAttemptFacts(o, s.AttemptID, "transport_closed", at+int64(wait)+120)
	facts.CloseFailed = !clean
	facts.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, Terminal: true, UploadEndBytes: 200, DownloadEndBytes: 1 << 20}}
	e.observeShortAttempt(shortAttemptReceipt{offer: o}, facts)
}

func TestMeasuredSlowdownAfterRoutineVisitUsesANewPaidRound(t *testing.T) {
	for _, which := range []string{"fresh", "coverage_in_between", "failed", "reloaded", "too_early", "other_phase", "changed_default", "other_window", "revoked", "spent", "same_burst"} {
		t.Run(which, func(t *testing.T) {
			p, e, f, x, peer := steadyReviewFixture(t, false)
			at := x.ObservedAtUnixMS
			for i := range e.responseStarts {
				s := &e.responseStarts[i]
				s.PayloadMS, s.InitialDataMS, s.ElapsedMS, s.ObservedAtUnixMS = s.ElapsedMS, 10, 5, s.StartedAtUnixMS+5
			}
			e = stagePayloadSample(t, p, e, f, x, e.responseStarts[8], at)
			first := e.shortOffer
			if first == nil || first.candidate != peer || first.recheck == nil || !first.recheck.steady || first.measure != measurePayload {
				t.Fatal("missing steady review")
			}
			payPayloadVisit(t, &e, at+20, 300, which != "failed")
			if which == "coverage_in_between" || which == "failed" {
				e.shortOffer = &runtimeShortExplorationOffer{issued: at + 500, until: at + 20000, original: x.Query.OriginalCandidateIdentity, candidate: "HK", measure: measurePayload}
				payPayloadVisit(t, &e, at+510, 320, true)
			}
			start := at + 1200
			switch which {
			case "reloaded":
				e.shortAttempt = shortAttemptState{}
			case "too_early":
				start = at + 250
			case "other_phase":
				e.shortAttempt.steady.measure = measureFirstReply
			case "changed_default":
				e.shortAttempt.steady.original = "different"
			case "other_window":
				e.shortBudget.StartedUnixMS++
			case "revoked":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "spent":
				e.shortBudget.Rechecks = shortReviewRoundLimit
			}
			slower := payloadRounds(t, x.CandidateIdentity, start, 423, 425, 421)
			if which == "same_burst" {
				for i := range slower {
					slower[i].StartedAtUnixMS = start
					slower[i].ObservedAtUnixMS = start + 5
				}
			}
			e.responseStarts = append(e.responseStarts, slower...)
			now := start + 1600
			next := stagePayloadSample(t, p, e, f, x, slower[2], now)
			o := next.shortOffer
			if which != "fresh" && which != "coverage_in_between" {
				if o != nil && o != e.shortOffer && o.recheck != nil {
					t.Fatal("unearned review")
				}
				return
			}
			if o == nil || o == first || o.recheck == nil || o.recheck.steady || o.candidate != peer || !o.recheck.current(next, peer, now) ||
				next.shortBudget.Rechecks != 2 || e.shortBudget.Rechecks != 1 || !slices.Equal(e.shortBudget.Reserved, next.shortBudget.Reserved) || next.shortBudget.StartedUnixMS != e.shortBudget.StartedUnixMS || next.shortAttempt.steady != nil {
				t.Fatal("real change did not earn a separately bounded review")
			}
			if e.shortAttempt.steady == nil {
				t.Fatal("new round mutated previous view")
			}
		})
	}
}

func TestDataRecheckKeepsEveryIncumbentVeto(t *testing.T) {
	p, e, f, x := shortRecheckFixture(t)
	at := x.ObservedAtUnixMS
	for i := range e.responseStarts {
		s := &e.responseStarts[i]
		s.PayloadMS, s.InitialDataMS, s.ElapsedMS, s.ObservedAtUnixMS = s.ElapsedMS, 10, 5, s.StartedAtUnixMS+5
	}
	extra := x.Query.Candidates[1]
	extra.Identity = "B"
	x.Query.Candidates = append(slices.Clone(x.Query.Candidates), extra)
	e.candidates = x.Query.Candidates
	e.shortBudget.Reserved = []uint16{0, 3, 3, 3}
	for _, id := range []string{"HK", "B"} {
		e.responseStarts = append(e.responseStarts, payloadRounds(t, id, at-6100, 160, 162, 164)...)
	}
	e = stagePayloadSample(t, p, e, f, x, e.responseStarts[5], at)
	first := e.shortOffer
	if first == nil || first.recheck == nil || first.candidate != "DIRECT" {
		t.Fatal("first comparison")
	}
	for i, id := range []string{"HK", "B"} {
		payPayloadVisit(t, &e, at+10, 49, true)
		s := payloadRounds(t, id, at+300, 310)[0]
		e.responseStarts = append(e.responseStarts, s)
		at += 750
		next := stagePayloadSample(t, p, e, f, x, s, at)
		o := next.shortOffer
		if o == nil || o == e.shortOffer || o.recheck == nil || o.recheck.attempts != uint16(i+2) || o.candidate != first.candidate || o.recheck.since != first.recheck.since || o.until != first.until ||
			o.recheck.serving[i] != id || e.shortBudget != next.shortBudget || !o.recheck.current(next, o.candidate, at) {
			t.Fatalf("lost bounded confirmation %d", i+2)
		}
		// A denied write may retry the same data observation only. The
		// primary and every intervening member must still be checked.
		retry := next
		retry.shortOffer = nil
		f.shortRetry = &runtimeShortExplorationRetry{offer: o, budget: next.shortBudget}
		got := stagePayloadSample(t, p, retry, f, x, s, at)
		if got.shortOffer != o || got.shortBudget != next.shortBudget {
			t.Fatal("lost original confirmation on retry")
		}
		f.shortRetry = nil
		e = next
	}
	if e.shortBudget.Rechecks != 1 || first.recheck.attempts != 1 {
		t.Fatal("new payment or mutation")
	}
	if e.shortOffer.recheck.sources() != [3]string{"US", "HK", "B"} {
		t.Fatal("wrong serving history")
	}
	for _, id := range e.shortOffer.recheck.sources() {
		next := e
		next.responseStarts = append(slices.Clone(e.responseStarts), payloadRounds(t, id, at+2, 42)...)
		if e.shortOffer.recheck.current(next, "DIRECT", at+80) {
			t.Fatalf("%s recovery failed to stop confirmation", id)
		}
	}

	key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
	if p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "B"}, RuntimeEnhancementTargetHealth{}, at+2) != nil {
		t.Fatal("confirmation survived withdrawal of the intervening member")
	}
}
