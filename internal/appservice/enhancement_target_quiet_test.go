package appservice

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type quietTestReceipt struct {
	*enhancementLearningTestWitness
	wait time.Duration
}

type quietHelloStopReceipt struct{ quietTestReceipt }

type quietFetchReceipt struct{ quietTestReceipt }

func (r quietFetchReceipt) TargetTCPUnansweredFetch() bool { return r.current }

func quietFetchVisit(p *runtimeEnhancementTargetLearner, e runtimeEnhancementTargetLearningEntry, f *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, chain runtimeScopedNativeChainCapture, id string, start, end, until int64, wait time.Duration, fetch bool) runtimeEnhancementTargetLearningEntry {
	x.AttemptID, x.ObservedAtUnixMS, x.ObservedUnixNS = id, end, end*1_000_000
	x.Windows[0].ObservedUnixNS = x.ObservedUnixNS
	f.facts.StartedAtUnixMS, f.facts.StartedUnixNS = start, start*1_000_000
	proof := quietTestReceipt{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: x}, wait}
	var w RuntimeEnhancementTargetOutcomeWitness = proof
	if fetch {
		w = quietFetchReceipt{proof}
	}
	return p.observeQuietClose(e, f, x, w, chain, until, end)
}

func TestQuietShortFetchStaggeredCancellation(t *testing.T) {
	// A player starts B just before A's close receipt, then C just before
	// B's. A and C have no overlap. Neither adjacent pair is independent.
	for _, mode := range []string{"proxy", "direct", "boundary", "gap", "parallel", "same-id", "duplicate-tail",
		"opaque", "other-generation", "expired", "retired", "retired-before-claim", "answer", "revoke"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x, chain := quietFixture(t, mode == "direct")
			base := x.ObservedAtUnixMS
			visit := func(id string, start, end, until int64, capture runtimeScopedNativeChainCapture, fetch bool) {
				e = quietFetchVisit(p, e, f, x, capture, id, base+start, base+end, base+until, 2500*time.Millisecond, fetch)
			}
			visit("a", -3000, 0, 60_000, chain, true)
			first := e
			generation := uint64(1)
			if mode == "other-generation" {
				generation++
			}
			tail, _ := scopedNativeChainCapture(scopedChainCustodyForTest(x.CandidateIdentity, generation))
			b, c, start, expiry := "b", "c", int64(2970), int64(30_000)
			switch mode {
			case "same-id":
				b = "a"
			case "duplicate-tail":
				c = "b"
			case "boundary":
				start = 4990
			case "gap":
				start = 4991
			case "parallel":
				start = 0
			case "expired":
				expiry = 5100
			}
			visit(b, -10, 2990, expiry, tail, mode != "opaque")
			if e.shortBudget != nil || e.shortOffer != nil {
				t.Fatal("overlapping requests counted as independent waits")
			}
			switch mode {
			case "retired":
				tail.custody.(*scopedChainTestCustody).current.Store(false)
			case "answer":
				e = e.endQuietRun(x.CandidateIdentity, base+250)
			case "revoke":
				no := false
				f.lease.private.binding.Permissions.ProxyToDirect = &no
			}
			visit(c, start, start+3000, 90_000, chain, true)
			switch mode {
			case "proxy", "direct", "boundary", "retired-before-claim":
				if e.shortOffer == nil || e.shortOffer.quiet != e.quiet || e.shortOffer.candidate == x.CandidateIdentity ||
					e.shortOffer.until != base+expiry || e.quiet.started != base-3000 || e.quiet.closed != base+start+3000 {
					t.Fatal("lost the continuous wait or extended its lease")
				}
				if mode == "retired-before-claim" {
					tail.custody.(*scopedChainTestCustody).current.Store(false)
				}
				key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
				p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
				claim := func() *runtimeShortExplorationOffer {
					return p.claimScopedComparison(context.Background(), f.lease, key, x.Query, nil, RuntimeEnhancementTargetHealth{}, base+9000, map[string]runtimeScopedNativeChainCapture{x.CandidateIdentity: chain}, true)
				}
				if (claim() != nil) != (mode != "retired-before-claim") || claim() != nil {
					t.Fatal("expected exactly one claim while all three witnesses remain current")
				}
			default:
				if e.shortBudget != nil || e.shortOffer != nil {
					t.Fatal("issued an unproved comparison")
				}
			}
			// The older immutable view must not have inherited B's timing.
			e = first
			visit("independent", 2970, 5970, 90_000, chain, true)
			if e.shortOffer != nil || e.shortBudget != nil {
				t.Fatal("overlap mutated an earlier snapshot")
			}
		})
	}
}

func TestQuietShortFetchRequiresTwoIndependentVerifiedWaits(t *testing.T) {
	for _, scenario := range []string{"proxy", "direct", "opaque-first", "opaque-second", "too-short", "wait-exceeds-life",
		"overlap", "tie", "gap", "duplicate", "long-first", "failed", "withdrawn", "answered", "bulk", "stale-chain", "no-grant"} {
		t.Run(scenario, func(t *testing.T) {
			p, e, f, x, c := quietFixture(t, scenario == "direct")
			now := x.ObservedAtUnixMS
			visit := func(start, at int64, id string, wait time.Duration, http bool) runtimeEnhancementTargetLearningEntry {
				return quietFetchVisit(p, e, f, x, c, id, start, at, at+300_000, wait, http)
			}
			if scenario == "long-first" {
				e = quietVisit(p, e, f, x, c, "a", now, 7*time.Second)
			} else {
				e = visit(now-3000, now, "a", 2500*time.Millisecond, scenario != "opaque-first")
			}
			if e.shortBudget != nil || e.shortOffer != nil {
				t.Fatal("one wait moved a request")
			}
			first := e.quiet
			start, id, wait := now+10, "b", 2*time.Second
			switch scenario {
			case "too-short":
				wait--
			case "wait-exceeds-life":
				wait = 4 * time.Second
			case "overlap":
				start = now - 1
			case "tie":
				start = now
			case "gap":
				start = now + 2001
			case "duplicate":
				id = "a"
			case "failed":
				x.CloseFailed = true
			case "withdrawn":
				e.quiet = nil
			case "answered":
				e = e.endQuietRun(x.CandidateIdentity, now+1)
			case "bulk":
				e.bulkActivity = &scopedBulkActivity{until: now + 10_000}
			case "stale-chain":
				c.custody.(*scopedChainTestCustody).current.Store(false)
			case "no-grant":
				no := false
				f.lease.private.binding.Permissions.ProxyToDirect = &no
			}
			next := visit(start, start+3000, id, wait, scenario != "opaque-second")
			if scenario == "proxy" || scenario == "direct" {
				if next.shortOffer == nil || next.shortOffer.quiet == nil || next.shortOffer.quiet == first ||
					next.shortOffer.candidate == x.CandidateIdentity || next.shortOffer.until != now+300_000 || e.shortBudget != nil {
					t.Fatal("expected one independent comparison under the original lease")
				}
			} else if next.shortOffer != nil || next.shortBudget != nil {
				t.Fatal("ineligible pair issued a comparison")
			}
		})
	}
}

func (r quietHelloStopReceipt) TargetTCPHelloPeerStop() bool { return r.current }

func TestQuietHelloStopUsesOnlyRemainingBudgetAndNeverMarksFailure(t *testing.T) {
	for _, mode := range []string{"first", "settled", "max", "restored", "pending", "same turn", "cancelled", "wrong ticket", "expired", "stale reply", "no proof", "large upload", "denied", "ordinary close"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x, c := quietFixture(t, true)
			now := x.ObservedAtUnixMS
			peer := e.candidates[1].Identity
			x.AttemptID = "stopped"
			x.Windows[0].ObservedUnixNS = now * 1_000_000
			old := &runtimeShortExplorationOffer{issued: now - 30_000, until: now + 50_000, original: x.CandidateIdentity, candidate: peer}
			old.claimedAt.Store(now - 29_000)
			budget := &runtimeShortExplorationBudget{StartedUnixMS: old.issued, Reserved: []uint16{0, 1}}
			e.shortBudget, e.shortOffer = budget, old
			e.shortAttempt = shortAttemptState{offer: old, id: "previous", terminal: true, answered: true, at: now - 28_000}
			ch, ok := scopedNativeChainCapture(scopedChainCustodyForTest(peer, 1))
			if !ok {
				t.Fatal("chain")
			}
			e.responseStarts = []runtimeScopedResponseStart{{AttemptID: "previous", CandidateIdentity: peer, ElapsedMS: 230, StartedAtUnixMS: now - 29_000, ObservedAtUnixMS: now - 28_770, ValidUntilUnixMS: now + 50_000, chain: ch}}
			switch mode {
			case "first":
				e.shortBudget, e.shortOffer, e.responseStarts = nil, nil, nil
				e.shortAttempt = shortAttemptState{}
			case "max":
				budget.Reserved[1] = shortExplorationSamples
			case "restored":
				e.shortOffer = nil
			case "pending":
				e.shortAttempt.terminal = false
			case "same turn":
				e.shortAttempt.at = f.facts.StartedAtUnixMS
			case "cancelled":
				old.claimedAt.Store(-1)
			case "wrong ticket":
				e.shortAttempt.offer = &runtimeShortExplorationOffer{}
			case "expired":
				budget.StartedUnixMS = now - defaultTransferDecisionTTLMS
			case "stale reply":
				e.responseStarts[0].ValidUntilUnixMS = now
			case "large upload":
				x.UploadBytes = 4097
				x.Windows[0].UploadEndBytes = 4097
			case "denied":
				no := false
				f.lease.private.binding.Permissions.DirectToProxy = &no
			}
			raw := quietTestReceipt{&enhancementLearningTestWitness{lease: f.lease, current: mode != "no proof", facts: x}, time.Millisecond}
			var w RuntimeEnhancementTargetOutcomeWitness = quietHelloStopReceipt{raw}
			if mode == "ordinary close" {
				w = raw
			}
			next := p.observeQuietClose(e, f, x, w, c, now+300_000, now)
			if len(next.snapshot.Records) != 0 {
				t.Fatal("weak observation wrote health")
			}
			switch mode {
			case "first", "expired":
				if next.shortOffer == nil || next.shortOffer == old || next.shortOffer.candidate != peer || next.shortBudget.StartedUnixMS != now || next.shortBudget.Reserved[1] != 1 {
					t.Fatal("first paid visit missing")
				}
			case "settled":
				if next.shortOffer == old || next.shortOffer.quiet == nil || next.shortOffer.firstMeasurement ||
					next.shortOffer.until != budget.StartedUnixMS+defaultTransferDecisionTTLMS || next.shortBudget.StartedUnixMS != budget.StartedUnixMS || next.shortBudget.Reserved[1] != 2 || budget.Reserved[1] != 1 {
					t.Fatal("comparison did not share the original immutable budget")
				}
			default:
				if next.shortOffer != e.shortOffer || next.shortBudget != e.shortBudget {
					t.Fatal("issued an unauthorized or unproved retry")
				}
			}
		})
	}
}

func (r quietTestReceipt) TargetTCPQuietWait() (time.Duration, bool) { return r.wait, r.current }

func quietFixture(t *testing.T, direct bool) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome, runtimeScopedNativeChainCapture) {
	t.Helper()
	makeFixture := shortExplorationFixture
	if direct {
		makeFixture = directShortFixture
	}
	p, e, f, x := makeFixture(t)
	e.responseStarts = nil
	chain, ok := scopedNativeChainCapture(scopedChainCustodyForTest(x.CandidateIdentity, 1))
	if !ok {
		t.Fatal("missing chain")
	}
	x.UploadBytes = 392
	x.DownloadBytes = 0
	x.Windows[0].DownloadEndBytes = 0
	x.Windows[0].UploadEndBytes = 392
	x.Selection.RankBasis = string(routing.RoutePlanReasonOriginalPreferred)
	e.nativeAuthenticated = true
	return p, e, f, x, chain
}

func quietVisit(p *runtimeEnhancementTargetLearner, e runtimeEnhancementTargetLearningEntry, f *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, chain runtimeScopedNativeChainCapture, id string, at int64, wait time.Duration) runtimeEnhancementTargetLearningEntry {
	x.AttemptID = id
	x.ObservedAtUnixMS = at
	x.ObservedUnixNS = at * 1_000_000
	f.facts.StartedAtUnixMS = at - 11_000
	f.facts.StartedUnixNS = f.facts.StartedAtUnixMS * 1_000_000
	x.Windows[0].ObservedUnixNS = x.ObservedUnixNS
	w := quietTestReceipt{&enhancementLearningTestWitness{lease: f.lease, facts: x, current: true}, wait}
	return p.observeQuietClose(e, f, x, w, chain, at+300_000, at)
}

func TestQuietComparisonExactGrantAndOneConcurrentClaim(t *testing.T) {
	for _, direct := range []bool{false, true} {
		p, e, f, x, chain := quietFixture(t, direct)
		now := x.ObservedAtUnixMS
		first := quietVisit(p, e, f, x, chain, "one", now, 7*time.Second)
		if first.quiet == nil || first.shortBudget != nil || first.shortOffer != nil {
			t.Fatal("one receipt changed rank")
		}
		for _, a := range []struct {
			id     string
			offset int64
		}{{"one", 12_000}, {"two", 10_000}, {"two", 11_000}, {"two", 300_000}} {
			v := quietVisit(p, first, f, x, chain, a.id, now+a.offset, 7*time.Second)
			if v.shortBudget != nil || v.shortOffer != nil {
				t.Fatal("repeated, parallel or expired receipt spent allowance", a)
			}
		}
		next := quietVisit(p, first, f, x, chain, "two", now+90_000, 6*time.Second)
		want := "DIRECT"
		if direct {
			want = x.Query.Candidates[1].Identity
		}
		if next.shortOffer == nil || next.shortOffer.candidate != want || next.shortOffer.until != now+300_000 || first.shortOffer != nil || first.shortBudget != nil {
			t.Fatal("comparison missing, unauthorized, or moved original expiry")
		}
		key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
		store := func(entry runtimeEnhancementTargetLearningEntry) {
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: entry}})
		}
		store(next)
		claim := func(at int64, c runtimeScopedNativeChainCapture) *runtimeShortExplorationOffer {
			return p.claimScopedComparison(context.Background(), f.lease, key, x.Query, nil, RuntimeEnhancementTargetHealth{}, at, map[string]runtimeScopedNativeChainCapture{x.CandidateIdentity: c}, true)
		}
		changed, _ := scopedNativeChainCapture(scopedChainCustodyForTest(x.CandidateIdentity, 2))
		if claim(now+300_000, chain) != nil || claim(now+100_000, changed) != nil {
			t.Fatal("expired or changed branch")
		}
		store(next.endQuietRun(x.CandidateIdentity, now+100_000))
		if claim(now+100_000, chain) != nil {
			t.Fatal("response did not cancel offer")
		}
		store(next)
		var wins atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 64; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if claim(now+100_000, chain) != nil {
					wins.Add(1)
				}
			}()
		}
		wg.Wait()
		if wins.Load() != 1 {
			t.Fatalf("got %d claims", wins.Load())
		}
		spent := quietVisit(p, next, f, x, chain, "third", now+150_000, 10*time.Second)
		if spent.shortOffer != next.shortOffer || claim(now+150_000, chain) != nil {
			t.Fatal("spent allowance reused")
		}
		restored := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(p.cache.view.Load())).view.Load().entries[key]
		if restored.quiet != nil || restored.shortOffer != nil || restored.shortBudget == nil {
			t.Fatal("restore recreated offer or forgot debit")
		}
	}
}

func TestQuietComparisonRejectsUntrustedOrAmbiguous(t *testing.T) {
	for _, scenario := range []string{"short", "missing", "oversize", "different", "denied", "explicit", "trial", "failed", "down", "udp", "fallback", "renewed", "bulk", "changed", "closed", "other", "stale"} {
		t.Run(scenario, func(t *testing.T) {
			p, e, f, x, c := quietFixture(t, false)
			now := x.ObservedAtUnixMS
			e = quietVisit(p, e, f, x, c, "one", now, 10*time.Second)
			wait := 7 * time.Second
			no := false
			switch scenario {
			case "short":
				wait = 6*time.Second - time.Nanosecond
			case "missing":
				wait = 12 * time.Second
			case "oversize":
				x.UploadBytes = 4097
				x.Windows[0].UploadEndBytes = 4097
			case "different":
				x.Windows[0].UploadEndBytes++
			case "denied":
				f.lease.private.binding.Permissions.ProxyToDirect = &no
			case "explicit":
				p.collection.private.catalog.NativeRules[0].ResolutionKind = routing.RuleResolutionConcreteRule
			case "trial":
				f.trial = &RuntimeEnhancementTransferTrial{}
			case "failed":
				x.CloseFailed = true
			case "down":
				x.Windows[0].DownloadEndBytes = 1
			case "udp":
				x.Query.Target.Identity.Protocol = routing.TargetUDP
			case "fallback":
				x.Selection.ActualAttemptLane = "ordered_prebusiness_fallback"
			case "renewed":
				x.Selection.RankBasis = string(routing.RoutePlanReasonShortExploration)
			case "bulk":
				e.bulkActivity = &scopedBulkActivity{until: now + 180_000}
			case "changed":
				c, _ = scopedNativeChainCapture(scopedChainCustodyForTest(x.CandidateIdentity, 2))
			case "closed":
				x.Windows[0].Terminal = false
			case "other":
				x.CandidateIdentity = "HK"
			case "stale":
				c.custody.(*scopedChainTestCustody).current.Store(false)
			}
			next := quietVisit(p, e, f, x, c, "two", now+90_000, wait)
			if next.shortBudget != nil || next.shortOffer != nil {
				t.Fatal("ineligible quiet comparison")
			}
		})
	}
}

// Member iteration is over native order, but reservation indices belong to
// the learning entry. Exercise a changed order without changing membership.
func TestQuietBackupContinuationRequiresExactSettledWait(t *testing.T) {
	for _, mode := range []string{"advance", "veto", "revoked", "unclaimed", "wrong-claim", "unsettled", "wrong-socket", "reply", "wrong-member", "instant-eof", "expired", "overlap", "new-chain", "old-default", "restore", "repeat"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x, original := quietFixture(t, true)
			first := x.Query.Candidates[1]
			other := first
			root, _, _ := strings.Cut(first.Identity, "/")
			other.Identity = root + "/rn1:" + strings.Repeat("c", 32)
			x.Query.Candidates = append(slices.Clone(x.Query.Candidates), other)
			e.candidates = []routing.ScopedNativeRankCandidate{other, x.Query.Candidates[0], first}
			now := x.ObservedAtUnixMS
			e = quietVisit(p, e, f, x, original, "original-one", now, 6*time.Second)
			e = quietVisit(p, e, f, x, original, "original-two", now+15_000, 6*time.Second)
			o := e.shortOffer
			if o == nil || o.candidate != first.Identity || !slices.Equal(e.shortBudget.Reserved, []uint16{0, 0, 1}) {
				t.Fatal("wrong initial offer")
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			captures := map[string]runtimeScopedNativeChainCapture{x.CandidateIdentity: original}
			claim := func(entry runtimeEnhancementTargetLearningEntry, at int64) *runtimeShortExplorationOffer {
				p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: entry}})
				return p.claimScopedComparison(t.Context(), f.lease, key, x.Query, nil, RuntimeEnhancementTargetHealth{}, at, captures, true)
			}
			if mode != "unclaimed" && claim(e, now+16_000) != o {
				t.Fatal("first claim")
			}
			prior := e
			c, ok := scopedNativeChainCapture(scopedChainCustodyForTest(first.Identity, 8))
			if !ok {
				t.Fatal("missing peer")
			}
			captures[first.Identity] = c
			at := now + 30_000
			wait := 7 * time.Second
			witness := shortAttemptReceipt{offer: o}
			x.Selection = &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(routing.RoutePlanReasonShortExploration), ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: first.Identity}
			x.CandidateIdentity = first.Identity
			id := "first-proxy"
			switch mode {
			case "veto":
				e = e.endQuietRun(o.original, at)
			case "wrong-claim":
				witness.offer = &runtimeShortExplorationOffer{}
			case "expired":
				at = o.until
			case "overlap":
				at = now + 24_000
			case "instant-eof":
				wait = time.Second
			case "revoked":
				no := false
				f.lease.private.binding.Permissions.DirectToProxy = &no
			case "old-default":
				original.custody.(*scopedChainTestCustody).current.Store(false)
			case "wrong-member":
				x.CandidateIdentity = other.Identity
			}
			a := shortAttemptFacts(o, id, "transport_closed", at)
			if mode == "unsettled" {
				a.Kind = "transport_progress"
			}
			if mode == "wrong-socket" {
				a.AttemptID = "unrelated"
			}
			e.observeShortAttempt(witness, a)
			if mode == "reply" {
				e.shortAttempt.answered = true
			}
			next := quietVisit(p, e, f, x, c, id, at, wait)
			switch mode {
			case "advance", "new-chain", "repeat", "restore":
				if next.shortOffer == nil || next.shortOffer.candidate != other.Identity || next.shortOffer.until != o.until || next.shortBudget.StartedUnixMS != prior.shortBudget.StartedUnixMS ||
					!slices.Equal(next.shortBudget.Reserved, []uint16{1, 0, 1}) || !slices.Equal(prior.shortBudget.Reserved, []uint16{0, 0, 1}) || len(prior.quiet.silent) != 0 {
					t.Fatal("missing second member, moved expiry, or previous view modified")
				}
				if mode == "new-chain" {
					replacement, _ := scopedNativeChainCapture(scopedChainCustodyForTest(first.Identity, 9))
					captures[first.Identity] = replacement
					if claim(next, at+20) != nil {
						t.Fatal("changed member generation retained a claim")
					}
					return
				}
				if mode == "restore" {
					p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: next}})
					restored := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(p.cache.view.Load())).view.Load().entries[key]
					if restored.quiet != nil || restored.shortOffer != nil || restored.shortBudget == nil || !slices.Equal(restored.shortBudget.Reserved, next.shortBudget.Reserved) {
						t.Fatal("restore lost debit or gained authority")
					}
					return
				}
				if mode == "repeat" {
					next = quietVisit(p, next, f, x, c, id, at, wait)
				}
				if claim(next.endQuietRun(first.Identity, at), at+1) != nil || claim(next, at+2) != next.shortOffer || claim(next, at+3) != nil {
					t.Fatal("lost live claim or admitted a repeat")
				}
			default:
				if next.shortOffer != e.shortOffer || next.shortBudget != e.shortBudget {
					t.Fatal("unexpected new comparison")
				}
			}
		})
	}
}

func TestQuietOnlyResponsesDuringTheWaitVetoComparison(t *testing.T) {
	for _, skew := range []int64{-1, 0, 1, 11_000, 12_000} {
		p, e, f, x, c := quietFixture(t, true)
		now := x.ObservedAtUnixMS
		start := now - 11_000
		e.paths = make([]routing.BoundPathRef, 1)
		rec := routing.TargetEvidenceRecord{Key: routing.TargetEvidenceKey{Path: e.paths[0], Level: routing.TargetEvidenceBidirectional},
			Events: []routing.TargetObservation{{Outcome: routing.TargetEvidenceSuccess, ObservedAtUnixMS: start + skew, ValidUntilUnixMS: now + 60_000}}}
		if skew <= 11_000 {
			e.snapshot.Records = []routing.TargetEvidenceRecord{rec}
		}
		e = quietVisit(p, e, f, x, c, "one", now, 6*time.Second)
		e.snapshot.Records = []routing.TargetEvidenceRecord{rec}
		e = quietVisit(p, e, f, x, c, "two", now+15_000, 6*time.Second)
		if (e.shortOffer != nil) != (skew < 0) {
			t.Fatalf("reply at start%+d ms: offered=%t", skew, e.shortOffer != nil)
		}
	}
}

func TestQuietDelayedPriorReplyDoesNotCancelNewerPeerStop(t *testing.T) {
	p, e, f, x, c := quietFixture(t, true)
	now := x.ObservedAtUnixMS
	x.AttemptID, x.StartedAtUnixMS, x.ObservedUnixNS = "hello", now-20, now*1_000_000
	x.Windows[0].ObservedUnixNS = x.ObservedUnixNS
	f.facts.StartedAtUnixMS, f.facts.StartedUnixNS = x.StartedAtUnixMS, x.StartedAtUnixMS*1_000_000
	w := quietHelloStopReceipt{quietTestReceipt{&enhancementLearningTestWitness{lease: f.lease, facts: x, current: true}, 10 * time.Millisecond}}
	e = p.observeQuietClose(e, f, x, w, c, now+300_000, now)
	if e.shortOffer == nil {
		t.Fatal("missing first admission")
	}
	for _, skew := range []int64{-1, 0, 1, 11} {
		reply := x
		reply.AttemptID, reply.StartedAtUnixMS, reply.ObservedAtUnixMS = "other", now-95, x.StartedAtUnixMS+skew
		reply.ObservedUnixNS, reply.DownloadBytes = reply.ObservedAtUnixMS*1_000_000, 123
		reply.Windows = slices.Clone(x.Windows)
		reply.Windows[0].ObservedUnixNS, reply.Windows[0].DownloadEndBytes = reply.ObservedUnixNS, 123
		next := e.observeQuietReply(reply, &enhancementLearningTestWitness{lease: f.lease, facts: reply, current: true}, c, now+300_000, now+1)
		if (next.shortOffer != nil) != (skew < 0) || next.shortBudget != e.shortBudget {
			t.Fatalf("observation %+d ms from start: offered=%t", skew, next.shortOffer != nil)
		}
	}
}

// A refreshed grant covers the *next* decision. The previous comparison
// only supplies a real response, with its original passive and DNS bounds.
func TestQuietOpeningResponseBoundByBothObservations(t *testing.T) {
	for _, direct := range []bool{false, true} {
		_, e, f, x, originalChain := quietFixture(t, direct)
		now := x.ObservedAtUnixMS
		original := x.Query.OriginalCandidateIdentity
		candidate := e.candidates[len(e.candidates)-1].Identity
		replyChain, ok := scopedNativeChainCapture(scopedChainCustodyForTest(candidate, 1))
		if !ok || candidate == original {
			t.Fatal("missing opposite branch")
		}
		wait := &scopedQuietHistory{original: original, attempt: "first", shortFetch: true, started: now - 8000, closed: now - 5000, until: now + 60_000, chain: originalChain}
		e.quiet = wait
		x.StartedAtUnixMS, x.CandidateIdentity, x.DownloadBytes = now-150, candidate, 1200
		x.Selection.SelectedCandidateIdentity, x.Selection.RankBasis = candidate, string(routing.RoutePlanReasonShortExploration)
		permit := &runtimeScopedSelectionTicket{
			openingTrial: true, openingWait: wait, issued: now - 200, until: now + 1000, lease: f.lease,
			ranked: routing.ScopedNativeRankResult{OrderedCandidateIdentities: []string{candidate, original}},
			facts:  RuntimeEnhancementTargetSelectionAdmissionFacts{Query: x.Query},
		}
		w := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: f.lease, current: true, facts: x}, ticket: &RuntimeEnhancementTargetSelectionTicket{private: permit}}
		for _, end := range []int64{now + 24_000, now + 120_000} {
			next := e.observeQuietReply(x, w, replyChain, end, now)
			if next.quiet == nil || next.quiet.reply != candidate || next.quiet.until != min(wait.until, end) || next.quiet == wait {
				t.Fatal("a new allocation lost the reply or extended an observation", direct, end)
			}
			if again := next.observeQuietReply(x, w, replyChain, now+200_000, now+100); again.quiet != next.quiet {
				t.Fatal("another window extended the original comparison")
			}
			if next.endQuietRun(original, now+2000).quiet != nil {
				t.Fatal("late response on the original path was ignored")
			}
		}
		if e.observeQuietReply(x, w, replyChain, now, now).quiet != wait ||
			e.observeQuietReply(x, w, replyChain, now+60_000, permit.until).quiet != wait {
			t.Fatal("expired observation or ticket minted a comparison")
		}
		other := *wait
		e.quiet = &other
		if e.observeQuietReply(x, w, replyChain, now+60_000, now).quiet != &other {
			t.Fatal("a substituted observation inherited the comparison")
		}
	}
}
