package appservice

import (
	"slices"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// The named candidates are deliberately in a different order from the
// activated pair. A ranked third candidate has no receipt and must not
// inherit participation from the two competing sockets.
func shortCoverageFixture(t *testing.T, serving string, waits ...uint32) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	p, e, f, x := shortExplorationFixture(t)
	now := x.ObservedAtUnixMS
	e.nativeAuthenticated = true
	e.responseStarts = shortChangeSamples(t, serving, now-1800, waits...)
	last := e.responseStarts[len(e.responseStarts)-1]
	x.CandidateIdentity, x.AttemptID = serving, last.AttemptID
	x.Selection.SelectedCandidateIdentity = serving
	f.facts.StartedAtUnixMS = last.StartedAtUnixMS
	return p, e, f, x
}

func observeShortContest(e runtimeEnhancementTargetLearningEntry, f *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, other string, at int64, claimed bool) runtimeEnhancementTargetLearningEntry {
	k := runtimeEnhancementLearningKey{OriginalAdapter: x.Query.OriginalAdapter, Target: x.Query.Target.Identity}
	ids := []string{x.CandidateIdentity, other}
	ticket := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{
		key: k, lease: f.lease, issued: at - 300, until: at + 300, ranked: routing.ScopedNativeRankResult{OrderedCandidateIdentities: ids},
	}}
	if claimed {
		ticket.private.raceCandidates.Store(2)
	}
	r := RuntimeEnhancementTLSHelloRace{PrimaryCandidateIdentity: ids[0], SecondaryCandidateIdentity: ids[1], WinnerCandidateIdentity: x.CandidateIdentity, WinnerAttemptID: x.AttemptID, ObservedAtUnixMS: at, ClientHelloToServerHelloUS: 170000}
	w := &tlsHelloTestWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: x}, r, ticket}
	return retainTLSHelloRace(e, k, w, x, x.ObservedAtUnixMS)
}

func TestShortCoverageAfterActualCompetition(t *testing.T) {
	for _, test := range []string{"lost", "unclaimed", "expired", "other_peer", "two_contests", "twice", "no_sibling", "reply_only", "body", "payload", "untested_direction"} {
		t.Run(test, func(t *testing.T) {
			p, e, f, x := shortCoverageFixture(t, "US", 183, 205, 199)
			x.Selection.ActualAttemptLane = "tls_hello_race"
			now := x.ObservedAtUnixMS
			other, at := "DIRECT", now-230
			want := "HK"
			switch test {
			case "unclaimed":
				want = "DIRECT"
			case "expired":
				at = now - shortSlowRetryMS
				want = "DIRECT"
			case "no_sibling":
				f.lease.private.binding.Permissions.WithinOriginalGroup = new(bool)
				want = ""
			case "other_peer", "untested_direction":
				other = "HK"
				want = "DIRECT"
			case "two_contests":
				e = observeShortContest(e, f, x, "DIRECT", now-410, true)
				other = "HK"
				want = ""
			}
			e = observeShortContest(e, f, x, other, at, test != "unclaimed")
			if test == "twice" {
				e = observeShortContest(e, f, x, other, at, true)
			}
			if test == "reply_only" || test == "body" || test == "payload" {
				measure := measureFirstReply
				expected := 1
				if test == "body" {
					measure = measureInitialData
					expected = 2
				}
				if test == "payload" {
					measure = measurePayload
					expected = 2
				}
				i := e.nextShortSample(shortCoverage{query: x.Query, binding: &f.lease.private.binding, budget: &runtimeShortExplorationBudget{Reserved: make([]uint16, 3)}, now: now, primary: e.responseStarts[2], measure: measure}).index
				if i != expected {
					t.Fatalf("phase %v candidate %d, want %d", measure, i, expected)
				}
				return
			}
			if test == "untested_direction" {
				e.responseStarts[1].ElapsedMS = 12
			}
			next := p.stageShortExploration(e, f, x, now, nil)
			o := next.shortOffer
			if want == "" {
				if o != nil || next.shortBudget != nil {
					t.Fatal("a completed handshake funded another whole request on its competitor")
				}
				return
			}
			if o == nil || o.candidate != want {
				t.Fatalf("got %+v, wanted %s", o, want)
			}
			if next.shortBudget.Reserved[2] != 0 && want != "DIRECT" {
				t.Fatal("ineligible candidate debited")
			}
		})
	}
}

func TestShortCoverageLateCompetitionRetiresOnlyPendingClaim(t *testing.T) {
	for _, test := range []string{"newer", "sibling", "expired_before_claim", "unclaimed", "two_contests"} {
		t.Run(test, func(t *testing.T) {
			p, e, f, x := shortCoverageFixture(t, "US", 140, 137, 154)
			now := x.ObservedAtUnixMS
			staged := p.stageShortExploration(e, f, x, now, nil)
			o := staged.shortOffer
			if o == nil || o.candidate != "DIRECT" {
				t.Fatal("missing unmeasured direct opportunity")
			}
			other, claimAt := "DIRECT", now+400
			if test == "sibling" {
				other = "HK"
			}
			if test == "expired_before_claim" {
				claimAt = now + shortSlowRetryMS + 400
			}
			x.ObservedAtUnixMS = now + 300
			staged = observeShortContest(staged, f, x, other, now+110, test != "unclaimed")
			if test == "two_contests" {
				staged = observeShortContest(staged, f, x, "HK", now+180, true)
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: staged}})
			claimed := p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, claimAt)
			allow := test == "sibling" || test == "unclaimed"
			if (claimed != nil) != allow || staged.shortBudget.Reserved[2] != 1 || !allow && o.claimedAt.Load() != -1 {
				t.Fatalf("claim=%t allowed=%t debit=%d stamp=%d", claimed != nil, allow, staged.shortBudget.Reserved[2], o.claimedAt.Load())
			}
		})
	}
}

func TestShortCoverageOnSelectedRouteRequiresCurrentDemand(t *testing.T) {
	for _, test := range []string{"fast", "spike", "sparse", "delayed", "sustained", "revoked", "newer", "changed_source", "exchange", "late_close", "overlap"} {
		t.Run(test, func(t *testing.T) {
			p, e, f, x := shortCoverageFixture(t, "DIRECT", 120, 127, 143)
			now := x.ObservedAtUnixMS
			expect := false
			switch test {
			case "fast", "spike", "exchange", "late_close":
				if test == "late_close" {
					now += 4_000
					x.ObservedAtUnixMS, x.ObservedUnixNS = now, now*1_000_000
				}
				if test == "fast" {
					f.facts.StartedAtUnixMS = now - 100
					e.responseStarts[2].StartedAtUnixMS = now - 100
				}
				for i := range e.responseStarts {
					r := &e.responseStarts[i]
					r.ElapsedMS = 25
					if test == "spike" && i == 2 {
						r.ElapsedMS = 183
					}
					r.ObservedAtUnixMS = r.StartedAtUnixMS + int64(r.ElapsedMS)
					if test == "exchange" {
						r.ShortExchangeMS = 330
						r.shortObserved = r.StartedAtUnixMS + 358
						expect = true
					}
				}
			case "sparse":
				e.responseStarts[0].StartedAtUnixMS -= shortSlowRetryMS
				e.responseStarts[0].ObservedAtUnixMS -= shortSlowRetryMS
			case "overlap":
				e.responseStarts[0].StartedAtUnixMS = e.responseStarts[1].StartedAtUnixMS
				e.responseStarts[0].ObservedAtUnixMS = e.responseStarts[1].ObservedAtUnixMS
			case "delayed":
				now += observationFreshnessMS + 2
			case "sustained", "newer", "changed_source", "revoked":
				expect = true
			}
			e = p.stageShortExploration(e, f, x, now, nil)
			o := e.shortOffer
			if !expect {
				if o != nil || e.shortBudget != nil {
					t.Fatal("no evidence for a full supplemental request")
				}
				return
			}
			if o == nil || o.serial == nil || o.until > now+responseComparisonTTLMS || o.candidate == "DIRECT" {
				t.Fatalf("missing bounded trial: %+v", o)
			}
			if test == "newer" {
				e.responseStarts = append(e.responseStarts, shortChangeSamples(t, "DIRECT", now+1, 15)...)
			}
			if test == "changed_source" {
				e.responseStarts[1].chain = runtimeScopedNativeChainCapture{}
			}
			if test == "revoked" {
				f.lease.private.binding.Permissions.WithinOriginalGroup = new(bool)
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
			got := p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+100)
			if (got != nil) != (test == "sustained" || test == "exchange") {
				t.Fatalf("unexpected trial eligibility, claim=%t", got != nil)
			}
		})
	}
}

// The initial request through the configured member is a measurement,
// even though it did not spend an exploration slot.
func TestShortCoverageUsesOrdinaryOriginalReceipt(t *testing.T) {
	for _, mode := range []string{"slow", "two replies", "brief lead", "recovered", "unmeasured", "expired", "new sibling", "slow primary"} {
		t.Run(mode, func(t *testing.T) {
			_, e, f, x := shortCoverageFixture(t, "DIRECT", 140, 135, 149)
			now := x.ObservedAtUnixMS
			peer := shortChangeSamples(t, "US", now-4500, 620)
			b := &runtimeShortExplorationBudget{StartedUnixMS: now - 7000, Reserved: []uint16{0, 3, 1}}
			plan := shortCoverage{binding: &f.lease.private.binding, query: x.Query, budget: b, now: now, measure: measureFirstReply, reviewGroup: true}
			want := 0
			switch mode {
			case "slow":
				want = -1
			case "two replies":
				peer = shortChangeSamples(t, "US", now-4500, 452, 487)
			case "brief lead":
				peer[0].ElapsedMS = 240
				peer[0].ObservedAtUnixMS = peer[0].StartedAtUnixMS + 240
			case "recovered":
				peer = append(peer, shortChangeSamples(t, "US", now-3100, 97)...)
			case "unmeasured":
				peer = nil
			case "expired":
				peer[0].ObservedAtUnixMS -= shortSlowRetryMS
				peer[0].StartedAtUnixMS -= shortSlowRetryMS
			case "new sibling":
				b.Reserved[1], want = 0, 1
			case "slow primary":
				e.responseStarts = shortChangeSamples(t, "DIRECT", now-1800, 140, 145, 393)
			}
			plan.responses, plan.primary = e.responseStarts, e.responseStarts[2]
			e.responseStarts = append(e.responseStarts, peer...)
			if got := e.nextShortSample(plan).index; got != want || b.Reserved[0] != 0 {
				t.Fatalf("candidate %d, want %d, original debit %d", got, want, b.Reserved[0])
			}
		})
	}
}

// A late body is not an early response. Run the actual candidate chooser
// on equal byte boundaries, with a fifth unmeasured relay. Neither timing
// is a prior until that route has collected enough independent samples.
func TestDeliveryConfirmationDoesNotRotateAllMembersFirst(t *testing.T) {
	for _, test := range []string{"first_block", "payload", "opposite", "near_tie", "overlap", "outlier", "spike", "stale", "untried_direction", "one_round", "original_only", "no_permission", "already_spent"} {
		t.Run(test, func(t *testing.T) {
			_, e, f, x := shortCoverageFixture(t, "DIRECT", 550, 558, 570)
			now := x.ObservedAtUnixMS
			for _, id := range []string{"a", "b", "c"} {
				e.candidates = append(e.candidates, routing.ScopedNativeRankCandidate{Identity: id, Direction: "proxy"})
			}
			x.Query.Candidates = e.candidates
			slot := 4
			ref := e.responseStarts
			// Make the three demand intervals independent, including the slow one.
			for i := range ref {
				ref[i].StartedAtUnixMS = now - int64(3-i)*1100
				ref[i].ObservedAtUnixMS = ref[i].StartedAtUnixMS + int64(ref[i].ElapsedMS)
			}
			peer := shortChangeSamples(t, e.candidates[slot].Identity, now-6_000, 292, 310)
			plan := shortCoverage{binding: &f.lease.private.binding, query: x.Query, budget: &runtimeShortExplorationBudget{Reserved: make([]uint16, 6)}, now: now, measure: measureInitialData, reviewGroup: true}
			want := slot
			switch test {
			case "payload":
				plan.measure = measurePayload
			case "opposite":
				_, direct, flow, outcome := directShortFixture(t)
				for _, h := range []string{"c", "d", "e", "f"} {
					c := direct.candidates[1]
					c.Identity = flow.lease.private.binding.Roots[1].RuntimeIdentity + "/rn1:" + strings.Repeat(h, 32)
					direct.candidates = append(direct.candidates, c)
				}
				e.candidates = direct.candidates
				plan.query = outcome.Query
				plan.query.Candidates = direct.candidates
				plan.binding = &flow.lease.private.binding
				if !plan.binding.directBackupSet(plan.query) {
					t.Fatal("not a reviewed backup group")
				}
				for i := range ref {
					ref[i].CandidateIdentity = direct.candidates[0].Identity
				}
				peer = shortChangeSamples(t, e.candidates[slot].Identity, now-6_000, 292, 310)
				plan.backupGroup = true
				plan.reviewGroup = false
			case "near_tie":
				peer[1].ElapsedMS = 436
				want = 0
			case "outlier":
				peer[1].ElapsedMS = 611
				want = 0
			case "overlap":
				peer[0].ObservedAtUnixMS = peer[1].StartedAtUnixMS + 1
				want = 0
			case "spike":
				ref[0].ElapsedMS = 161
				want = 0
			case "one_round":
				ref[0].ObservedAtUnixMS = now
				want = 0
			case "stale":
				peer[0].StartedAtUnixMS -= shortSlowRetryMS
				peer[0].ObservedAtUnixMS -= shortSlowRetryMS
				want = 0
			case "untried_direction":
				for i := range ref {
					ref[i].CandidateIdentity = "US"
				}
				want = 2
			case "original_only":
				// A proxy-to-direct grant still permits the exact original
				// path on a data comparison, but never an ungranted sibling.
				f.lease.private.binding.Permissions.WithinOriginalGroup = new(bool)
				want = 0
			case "no_permission":
				f.lease.private.binding.Permissions.WithinOriginalGroup = new(bool)
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
				want = -1
			case "already_spent":
				plan.budget.Reserved[slot] = shortExplorationSamples
				want = 0
			}
			for i := range peer {
				peer[i].InitialDataMS = peer[i].ElapsedMS
				if plan.measure == measurePayload {
					peer[i].PayloadMS = peer[i].ElapsedMS
					peer[i].InitialDataMS = 34
				}
				peer[i].ElapsedMS = 11
			}
			e.responseStarts = append(ref, peer...)
			plan.responses = ref
			plan.primary = ref[2]
			plan.slowFloor = slowResponseFloor(ref, plan.primary, now)
			if i := e.nextShortSample(plan).index; i != want {
				t.Fatalf("slot %d, want %d", i, want)
			}
		})
	}
}

// After the rule's original path has had its download baseline turns,
// short comparisons must still be able to return to the earlier winner.
func TestShortCoverageLatestWinnerRemainsEligible(t *testing.T) {
	_, e, f, x := shortCoverageFixture(t, "US", 169, 182, 220)
	now := x.ObservedAtUnixMS
	prior := observeShortContest(e, f, x, "DIRECT", now-360, true)
	if !prior.lostCoverageRace(2, 0, now) || prior.lostCoverageRace(0, 0, now) {
		t.Fatal("wrong loser")
	}
	y := x
	y.CandidateIdentity, y.AttemptID = "DIRECT", "later"
	next := observeShortContest(prior, f, y, "US", now-180, true)
	if next.lostCoverageRace(2, 0, now) || !next.lostCoverageRace(0, 0, now) || next.lostCoverageRace(1, 0, now) || !prior.lostCoverageRace(2, 0, now) {
		t.Fatal("later result corrupted another decision or an unrelated actor")
	}
	replay := observeShortContest(next, f, x, "DIRECT", now-360, true)
	if replay.lostCoverageRace(2, 0, now) {
		t.Fatal("older receipt displaced winner")
	}
}

func TestRepeatedTLSLossRequiresIndependentAuthorizedComparisons(t *testing.T) {
	_, e, f, x := shortCoverageFixture(t, "US", 190, 210, 195)
	q, now := x.Query, x.ObservedAtUnixMS
	group := []string{"US", "HK"}
	captures := map[string]runtimeScopedNativeChainCapture{}
	for _, c := range q.Candidates {
		captures[c.Identity] = runtimeScopedNativeChainCapture{custody: &backupRaceCustody{scopedChainCustodyForTest(c.Identity, 1), true}}
	}
	first := observeShortContest(e, f, x, "DIRECT", now-800, true)
	x.AttemptID = "second"
	overlap := observeShortContest(first, f, x, "DIRECT", now-600, true)
	unclaimed := observeShortContest(first, f, x, "DIRECT", now-50, false)
	second := observeShortContest(first, f, x, "DIRECT", now-100, true)
	if ids := second.tlsChallengers(q, captures, now, group); len(ids) != 1 || ids[0] != "HK" {
		t.Fatal("untried sibling not covered", ids)
	}
	if second.shortBudget != e.shortBudget || second.shortOffer != e.shortOffer {
		t.Fatal("handshake consumed a serial trial")
	}
	later := x
	later.CandidateIdentity, later.AttemptID = "DIRECT", "recovered"
	won := observeShortContest(second, f, later, "US", now-20, true)
	retired := second
	retired.chainFence = &runtimeScopedTransferChainFence{}
	retired.chainFence.retired.Store(1)
	restored := second
	restored.nativeAuthenticated = false
	early := second
	early.tlsComparedAt[2] = now + 1
	for name, sample := range map[string]runtimeEnhancementTargetLearningEntry{
		"single": first, "overlap": overlap, "unclaimed": unclaimed, "restored": restored, "retired": retired, "future": early, "later win": won,
	} {
		if ids := sample.tlsChallengers(q, captures, now, group); len(ids) != 0 {
			t.Fatal(name, ids)
		}
	}
	if ids := second.tlsChallengers(q, captures, now-100+shortSlowRetryMS, group); len(ids) > 0 {
		t.Fatal("expired comparison still moved sibling")
	}
	if ids := second.tlsChallengers(q, captures, now, []string{"US", "outside"}); len(ids) > 0 {
		t.Fatal("used another group", ids)
	}
	changed := q
	changed.Candidates = append([]routing.ScopedNativeRankCandidate(nil), q.Candidates...)
	changed.Candidates[1].Identity = "different"
	if ids := second.tlsChallengers(changed, captures, now, group); len(ids) > 0 {
		t.Fatal("candidate revision retained coverage")
	}
	changed.Candidates[1] = q.Candidates[1]
	changed.Candidates[0], changed.Candidates[2] = changed.Candidates[2], changed.Candidates[0]
	if ids := second.tlsChallengers(changed, captures, now, group); len(ids) != 1 || ids[0] != "HK" {
		t.Fatal("confused native and ledger order", ids)
	}
	captures["HK"].custody.(*backupRaceCustody).allowed = false
	if ids := second.tlsChallengers(q, captures, now, group); len(ids) > 0 {
		t.Fatal("unsupported transport", ids)
	}
}

func TestShortCoverageRevisitsOldestComparableReply(t *testing.T) {
	plan := shortCoverage{reviewGroup: true, primary: runtimeScopedResponseStart{ElapsedMS: 790}}
	classify := func(direction string, start int64, waits ...uint32) explorationChoice {
		return plan.sampleOrder(routing.ScopedNativeRankCandidate{Direction: direction}, shortChangeSamples(t, "peer", start, waits...))
	}
	// Small gaps do not entitle the most recently tried peer to all
	// remaining confirmations. Use its latest receipt, even out of order.
	for _, direction := range []string{"proxy", "direct"} {
		older := classify(direction, 80_000, 830)
		newer := classify("proxy", 81_000, 827)
		if !older.before(newer) || newer.before(older) || newer.before(newer) {
			t.Fatal("jitter overruled the age of a comparable reply")
		}
		samples := append(shortChangeSamples(t, "peer", 82_000, 820), shortChangeSamples(t, "peer", 79_000, 831)...)
		if !newer.before(plan.sampleOrder(routing.ScopedNativeRankCandidate{Direction: direction}, samples)) {
			t.Fatal("a peer with fresh evidence jumped the queue")
		}
		unseen := classify("proxy", 0)
		clear := classify("proxy", 83_000, 112)
		if !classify("direct", 0).before(clear) || !clear.before(unseen) || !unseen.before(older) ||
			!classify("proxy", 81_000, 570).before(older) || !older.before(classify("proxy", 78_000, 1100)) {
			t.Fatal("age displaced discovery or a material timing difference")
		}
	}
	plan.measure = measureInitialData
	if !classify("proxy", 81_000, 827).before(classify("proxy", 80_000, 830)) {
		t.Fatal("reply tie-breaking changed delivery ordering")
	}
}

func TestShortCoverageModerateJitterHasABoundedPause(t *testing.T) {
	const now = 100_000
	source := shortChangeSamples(t, "serving", 96_000, 180, 420, 180)
	slow := shortChangeSamples(t, "peer", 92_000, 825)
	edge := slow[0].ObservedAtUnixMS + shortTrialSpacingMS
	for _, order := range [][]runtimeScopedResponseStart{source, {source[1], source[2], source[0]}} {
		if !deferSlowShortSample(order, slow, edge-1) || deferSlowShortSample(order, slow, edge) {
			t.Fatal("jitter pause must expire from the actual peer receipt")
		}
	}
	if !deferSlowShortSample(source, shortChangeSamples(t, "peer", 92_000, 855), edge) {
		t.Fatal("a clear loss was shortened to the jitter window")
	}
	for _, tc := range []struct {
		name    string
		a, b, c uint32
		peer    []runtimeScopedResponseStart
	}{
		{"two slow replies", 420, 420, 180, slow},
		{"large spike", 180, 500, 180, slow},
		{"competitive peer", 180, 420, 180, shortChangeSamples(t, "peer", 92_000, 769)},
		{"peer recovery", 180, 420, 180, append(slow, shortChangeSamples(t, "peer", 98_000, 98)...)},
		{"future peer", 180, 420, 180, shortChangeSamples(t, "peer", now, 825)},
	} {
		if deferSlowShortSample(shortChangeSamples(t, "serving", 96_000, tc.a, tc.b, tc.c), tc.peer, now) {
			t.Error("unexpected pause", tc.name)
		}
	}
	for _, start := range []int64{0, source[1].ObservedAtUnixMS - 1, source[1].ObservedAtUnixMS} {
		rows := slices.Clone(source)
		rows[2].StartedAtUnixMS = start
		if deferSlowShortSample(rows, slow, now) {
			t.Fatal("missing or overlapping start counted as a separate observation")
		}
	}
	for i := range source {
		source[i].ShortExchangeMS = source[i].ElapsedMS
		source[i].ElapsedMS = 30
	}
	slow[0].ElapsedMS, slow[0].ShortExchangeMS = 33, 825
	if !deferSlowShortSample(source, slow, now) {
		t.Error("missed consistent exchange comparison")
	}
	slow[0].ShortExchangeMS = 0
	if deferSlowShortSample(source, slow, now) {
		t.Error("compared incompatible phases")
	}
}

// A second unknown proxy can be subject to a long shared cooldown. A
// completed fast trial needs one more independent source receipt first.
func TestShortCoverageKeepsRoomForPaidConfirmation(t *testing.T) {
	for _, mode := range []string{"lead", "reversal", "near tie", "slow trial", "unpaid", "no receipt", "overlap", "open", "stale", "body", "mixed chain", "lost permission"} {
		t.Run(mode, func(t *testing.T) {
			_, e, f, x := directShortFixture(t)
			b, now := &f.lease.private.binding, x.ObservedAtUnixMS
			unseen := e.candidates[1]
			unseen.Identity = b.Roots[1].RuntimeIdentity + "/rn1:" + strings.Repeat("c", 32)
			e.candidates = append(e.candidates, unseen)
			x.Query.Candidates = e.candidates
			ref := shortChangeSamples(t, x.Query.OriginalCandidateIdentity, now-1600, 240, 242, 241)
			peer := shortChangeSamples(t, e.candidates[1].Identity, now-1300, 24)[0]
			peer.explored = true
			for _, row := range []*runtimeScopedResponseStart{&ref[0], &ref[1], &ref[2], &peer} {
				row.interactionEnd = row.ObservedAtUnixMS
				row.interactionOriginal = x.Query.OriginalCandidateIdentity
				row.interactionFamily = x.Query.SpeedDestination.Family
			}
			p := shortCoverage{binding: b, query: x.Query, now: now, matchedFallback: true, backupGroup: true,
				early: true, responses: ref[:2], primary: ref[1], budget: &runtimeShortExplorationBudget{Reserved: []uint16{0, 1, 0}}}
			want := 2
			switch mode {
			case "lead", "reversal":
				want = -1
			case "near tie":
				peer.interactionEnd = peer.StartedAtUnixMS + 180
			case "slow trial":
				peer.interactionEnd = peer.StartedAtUnixMS + 300
			case "unpaid":
				peer.explored = false
			case "no receipt":
				p.budget.Reserved[1] = 0
			case "overlap":
				peer.StartedAtUnixMS = ref[0].interactionEnd - 1
			case "open":
				peer.interactionEnd = 0
			case "stale":
				peer.ValidUntilUnixMS = now
			case "body":
				peer.PayloadMS = 88
			case "mixed chain":
				peer.interactionOriginal = "other"
			case "lost permission":
				b.Permissions.DirectToProxy = new(bool)
				want = -1
			}
			e.responseStarts = []runtimeScopedResponseStart{ref[0], peer, ref[1]}
			if got := e.nextShortSample(p).index; got != want {
				t.Fatalf("second original chose %d, want %d", got, want)
			}
			if want != -1 || mode == "lost permission" {
				return
			}
			if mode == "reversal" {
				ref[2].ElapsedMS = 52
				ref[2].ObservedAtUnixMS = ref[2].StartedAtUnixMS + 52
				ref[2].interactionEnd = ref[2].ObservedAtUnixMS
			}
			p.early, p.responses, p.primary = false, ref, ref[2]
			e.responseStarts = append(e.responseStarts, ref[2])
			want = 1
			if mode == "reversal" {
				want = 2
			}
			if got := e.nextShortSample(p).index; got != want {
				t.Fatalf("third original chose %d, want %d", got, want)
			}
		})
	}
}
