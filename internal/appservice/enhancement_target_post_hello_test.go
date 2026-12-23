package appservice

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func heldOpening(t *testing.T) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	p, e, f, x := shortExplorationFixture(t)
	e.nativeAuthenticated = true
	e.responseStarts = slices.Clone(e.responseStarts[1:])
	x.UploadBytes, x.DownloadBytes = 500, 3000
	x.Windows[0].UploadEndBytes, x.Windows[0].DownloadEndBytes = int64(x.UploadBytes), int64(x.DownloadBytes)
	now := x.ObservedAtUnixMS
	for i := range e.responseStarts {
		row := &e.responseStarts[i]
		row.StartedAtUnixMS = now - int64(2-i)*7000
		row.ObservedAtUnixMS = row.StartedAtUnixMS + 120
		row.postHelloClosed = row.StartedAtUnixMS + 7000
		row.ElapsedMS = 120
	}
	e.responseStarts[0].postHelloClosed -= 150
	f.facts.StartedAtUnixMS = e.responseStarts[1].StartedAtUnixMS
	f.facts.StartedUnixNS = f.facts.StartedAtUnixMS * 1000000
	return p, e, f, x
}

func postHelloDeadline(rows []runtimeScopedResponseStart, now, issued int64) int64 {
	until, _ := postHelloReceipts(rows, now, issued)
	return until
}

func TestPostHelloOnlyTwoIndependentSimilarLiveWaits(t *testing.T) {
	_, e, _, x := heldOpening(t)
	now := x.ObservedAtUnixMS
	rows := e.responseStarts
	if postHelloDeadline(rows, now, now) != now+responseComparisonTTLMS || postHelloDeadline(rows[1:], now, now) != 0 {
		t.Fatal("wrong interval or one sample was enough")
	}
	copyRows := slices.Clone(rows)
	slices.Reverse(copyRows)
	if postHelloDeadline(copyRows, now, now) != now+responseComparisonTTLMS {
		t.Fatal("receipt arrival order influenced measurement")
	}
	for name, mutate := range map[string]func([]runtimeScopedResponseStart){
		"same attempt":    func(v []runtimeScopedResponseStart) { v[1].AttemptID = v[0].AttemptID },
		"same batch":      func(v []runtimeScopedResponseStart) { v[1].StartedAtUnixMS = v[0].StartedAtUnixMS },
		"overlap":         func(v []runtimeScopedResponseStart) { v[1].StartedAtUnixMS = v[0].postHelloClosed },
		"first got reply": func(v []runtimeScopedResponseStart) { v[0].postHelloClosed = 0 },
		"last got reply":  func(v []runtimeScopedResponseStart) { v[1].postHelloClosed = 0 },
		"another path":    func(v []runtimeScopedResponseStart) { v[0].CandidateIdentity = "HK" },
		"earlier trial":   func(v []runtimeScopedResponseStart) { v[0].explored = true },
		"withdrawn chain": func(v []runtimeScopedResponseStart) {
			v[0].chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("US", 2))
		},
		"brief":    func(v []runtimeScopedResponseStart) { v[1].postHelloClosed = v[1].ObservedAtUnixMS + 3099 },
		"variable": func(v []runtimeScopedResponseStart) { v[0].postHelloClosed -= 1500 },
		"future":   func(v []runtimeScopedResponseStart) { v[1].postHelloClosed++ },
	} {
		v := slices.Clone(rows)
		mutate(v)
		if got := postHelloDeadline(v, now, now); got != 0 {
			t.Errorf("%s produced deadline %d", name, got)
		}
	}
	next := rows[1]
	next.AttemptID = "later"
	next.StartedAtUnixMS = now + 1
	next.ObservedAtUnixMS = now + 3
	next.postHelloClosed = 0
	if postHelloDeadline(append(slices.Clone(rows), next), now+4, now) != 0 {
		t.Fatal("a later reply failed to cancel the comparison")
	}
	copyRows[1].ValidUntilUnixMS = now + 15
	if postHelloDeadline(copyRows, now, now) != now+15 {
		t.Fatal("source lifetime extended")
	}
}

func TestPostHelloReservesExactlyOneEligibleComparison(t *testing.T) {
	p, e, f, x := heldOpening(t)
	now := x.ObservedAtUnixMS
	next := p.stageShortExploration(e, f, x, now, nil)
	o := next.shortOffer
	if o == nil || o.candidate != "DIRECT" || o.source != "US" || !o.postHello || o.until != now+responseComparisonTTLMS || next.shortBudget.Reserved[2] != 1 || e.shortBudget != nil || e.shortOffer != nil {
		t.Fatal("no bounded offer", o)
	}
	key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
	view := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: next}}
	p.cache.view.Store(view)
	chain := map[string]runtimeScopedNativeChainCapture{"US": e.responseStarts[0].chain}
	claim := func(at int64) *runtimeShortExplorationOffer {
		return p.claimScopedComparison(context.Background(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, at, chain, false)
	}
	if claim(now+responseComparisonTTLMS) != nil {
		t.Fatal("expired offer")
	}
	var wins atomic.Int32
	var work sync.WaitGroup
	for range 24 {
		work.Add(1)
		go func() {
			defer work.Done()
			if claim(now+1) == o {
				wins.Add(1)
			}
		}()
	}
	work.Wait()
	if wins.Load() != 1 {
		t.Fatalf("concurrent claims=%d", wins.Load())
	}
	if v := next.offerAfterHello(f, x, e.responseStarts, now+2, o.until); v.shortBudget != next.shortBudget || v.shortOffer != o {
		t.Fatal("a later receipt refunded the trial")
	}
}

func TestPostHelloNeverBypassesGrantOrCompetingDemand(t *testing.T) {
	for _, mode := range []string{"revoked", "competing", "inactive", "failed", "old", "superseded", "stale budget", "not MATCH", "budget"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := heldOpening(t)
			now := x.ObservedAtUnixMS
			switch mode {
			case "revoked":
				off := false
				f.lease.private.binding.Permissions.ProxyToDirect = &off
			case "competing":
				e.transfer = &runtimeScopedTransferState{}
				e.transfer.Decision.ValidUntilUnixMS = now + 10000
			case "inactive":
				e.nativeAuthenticated = false
			case "failed":
				x.CloseFailed = true
			case "old":
				now += observationFreshnessMS + 1
			case "superseded":
				e.responseStarts[0].ValidUntilUnixMS = now
			case "stale budget":
				f.shortRetry = &runtimeShortExplorationRetry{}
			case "not MATCH":
				// The native catalog maps every non-MATCH rule to a concrete occurrence.
				r := &p.collection.private.catalog.NativeRules[0]
				r.RuleKind, r.ResolutionKind = "DOMAIN", routing.RuleResolutionConcreteRule
			case "budget":
				e.shortBudget = &runtimeShortExplorationBudget{Reserved: []uint16{0, 0, 1}, StartedUnixMS: now - 1}
			}
			v := p.stageShortExploration(e, f, x, now, nil)
			if v.shortOffer != nil || v.shortBudget != e.shortBudget {
				t.Fatal("unexpected offer", v.shortOffer)
			}
		})
	}
}

func TestPostHelloRetryReusesOriginalWindowAndClaim(t *testing.T) {
	p, e, f, x := heldOpening(t)
	now := x.ObservedAtUnixMS
	x.Windows[0].Sequence = 2
	staged := p.stageShortExploration(e, f, x, now, nil)
	if staged.shortOffer == nil {
		t.Fatal("no offer")
	}
	original, budget := staged.shortOffer, staged.shortBudget
	f.shortRetry = &runtimeShortExplorationRetry{offer: original, budget: budget}
	e.shortBudget = budget
	check := func(eligible bool) {
		t.Helper()
		next := p.stageShortExploration(e, f, x, now+42, nil)
		if eligible != (next.shortOffer == original) || next.shortBudget != e.shortBudget || !eligible && next.shortOffer != nil {
			t.Fatal("wrong retry or duplicate debit")
		}
	}
	check(true)
	e.shortBudget = &runtimeShortExplorationBudget{Reserved: slices.Clone(budget.Reserved), StartedUnixMS: budget.StartedUnixMS}
	check(false)
	e.shortBudget = budget
	x.Windows[0].Sequence = 3
	check(false)
	x.Windows[0].Sequence = 2
	if !original.claim(context.Background(), now+1) {
		t.Fatal("expected first claim")
	}
	check(false)
}

func TestPostHelloReplyCannotOutliveSource(t *testing.T) {
	p, e, f, x := heldOpening(t)
	now := x.ObservedAtUnixMS
	e = p.stageShortExploration(e, f, x, now, nil)
	o := e.shortOffer
	if o == nil || !o.claim(context.Background(), now+10) {
		t.Fatal("missing trial")
	}
	second, ok := scopedNativeChainCapture(scopedChainCustodyForTest(o.candidate, 1))
	if !ok {
		t.Fatal("missing trial chain")
	}
	e.responseStarts = append(e.responseStarts, runtimeScopedResponseStart{
		AttemptID: "actual", CandidateIdentity: o.candidate, StartedAtUnixMS: now + 20, ObservedAtUnixMS: now + 55,
		ValidUntilUnixMS: now + 90000, chain: second, explored: true,
	})
	e.shortAttempt = shortAttemptState{offer: o, id: "actual", at: now + 137, terminal: true, answered: true, shortReply: true, postHelloReply: true}
	ticket := &runtimeScopedSelectionTicket{learner: p, lease: f.lease, key: runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: x.Query}, captures: map[string]runtimeScopedNativeChainCapture{"US": e.responseStarts[0].chain, o.candidate: second}}
	ticket.key.Scope.ProfileID = p.profile.ID
	active := func(v runtimeEnhancementTargetLearningEntry, at int64) bool {
		return ticket.postHelloReply(&v, at, at+5050) != nil
	}
	if !active(e, now+200) || active(e, o.until-5050) {
		t.Fatal("reply was lost or crossed a setup boundary")
	}
	for name, change := range map[string]func(v *runtimeEnhancementTargetLearningEntry){
		"hello alone":   func(v *runtimeEnhancementTargetLearningEntry) { v.shortAttempt.postHelloReply = false },
		"copied claim":  func(v *runtimeEnhancementTargetLearningEntry) { v.shortAttempt.offer = &runtimeShortExplorationOffer{} },
		"other receipt": func(v *runtimeEnhancementTargetLearningEntry) { v.shortAttempt.id = "different" },
		"new path": func(v *runtimeEnhancementTargetLearningEntry) {
			v.responseStarts[2].chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest(o.candidate, 2))
		},
		"binding change": func(v *runtimeEnhancementTargetLearningEntry) {
			v.responseStarts[0].chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("US", 2))
		},
		"no live authority": func(v *runtimeEnhancementTargetLearningEntry) { v.nativeAuthenticated = false },
		"too slow":          func(v *runtimeEnhancementTargetLearningEntry) { v.shortAttempt.at = now + 2200 },
		"recovery": func(v *runtimeEnhancementTargetLearningEntry) {
			v.responseStarts = append(v.responseStarts, runtimeScopedResponseStart{AttemptID: "recovered", CandidateIdentity: "US", StartedAtUnixMS: now + 30, ObservedAtUnixMS: now + 60, ValidUntilUnixMS: now + 9000, chain: e.responseStarts[0].chain})
		},
	} {
		v := e
		v.responseStarts = slices.Clone(e.responseStarts)
		change(&v)
		if active(v, now+2500) {
			t.Error(name)
		}
	}
	denied := false
	f.lease.private.binding.Permissions.ProxyToDirect = &denied
	if active(e, now+1000) {
		t.Fatal("revoked grant still influences selection")
	}
}

type livePostHelloProbe struct {
	RuntimeEnhancementTargetOutcomeWitness
	cancelled <-chan struct{}
}

func (p livePostHelloProbe) TargetTCPPendingPostHello() (time.Duration, <-chan struct{}) {
	return 6 * time.Second, p.cancelled
}

func TestPostHelloHalfCloseRequiresLivePermissionAndProgress(t *testing.T) {
	for _, mode := range []string{"authorized", "missing veto", "revoked", "serial", "one attempt", "hedge off", "missing window", "invalid bytes", "terminal", "error", "missing owner"} {
		t.Run(mode, func(t *testing.T) {
			p, _, f, x := heldOpening(t)
			f.learner = p
			allow := true
			f.lease.private.binding.Permissions.Hedge = &allow
			policy := &p.collection.private.planning.Behavior
			policy.MaxParallelAttempts = 2
			policy.FallbackPermissions.AllowHedge = true
			x.Kind = "transport_progress"
			x.Windows[0].Terminal = false
			done := make(chan struct{})
			switch mode {
			case "missing veto":
				done = nil
			case "revoked":
				close(done)
			case "serial":
				allow = false
			case "one attempt":
				policy.MaxParallelAttempts = 1
			case "hedge off":
				policy.FallbackPermissions.AllowHedge = false
			case "missing window":
				x.Windows = nil
			case "invalid bytes":
				x.UploadBytes++
			case "terminal":
				x.Kind = "transport_closed"
				x.Windows[0].Terminal = true
			case "error":
				x.CloseFailed = true
			case "missing owner":
				f = nil
			}
			d, cancel := postHelloInterval(livePostHelloProbe{cancelled: done}, x, f)
			if mode == "authorized" {
				if d != 6*time.Second || cancel != done {
					t.Fatal("valid provisional interval lost")
				}
			} else if d != 0 || cancel != nil {
				t.Fatal("unauthorized provisional interval", mode)
			}
		})
	}
}

func TestPostHelloLiveWaitWithdrawnBeforeAndAfterSelection(t *testing.T) {
	for i := range 2 {
		for _, after := range []bool{false, true} {
			p, e, f, x := heldOpening(t)
			f.learner = p
			yes := true
			f.lease.private.binding.Permissions.Hedge = &yes
			policy := &p.collection.private.planning.Behavior
			policy.MaxParallelAttempts = 2
			policy.FallbackPermissions.AllowHedge = true
			source := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
			for j := range source {
				e.responseStarts[j].postHelloCancel = source[j]
			}
			now := x.ObservedAtUnixMS
			x.Kind = "transport_progress"
			x.Windows[0].Terminal = false
			next := p.stageShortExploration(e, f, x, now, nil)
			o := next.shortOffer
			if o == nil || !o.postHello || o.waits[0] != source[0] || o.waits[1] != source[1] {
				t.Fatal("lost live source")
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			view := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: next}}
			ticket := &runtimeScopedSelectionTicket{shortOffer: o, issued: now, key: key, learner: p, lease: f.lease, captures: map[string]runtimeScopedNativeChainCapture{"US": e.responseStarts[0].chain}}
			if !ticket.currentPublication(view) || !ticket.waitingSourceCurrent(&next, o, now) {
				t.Fatal("live offer unavailable")
			}
			if after && !o.claim(context.Background(), now) {
				t.Fatal("no first claim")
			}
			close(source[i])
			if ticket.currentPublication(view) || ticket.waitingSourceCurrent(&next, o, now) || o.claim(context.Background(), now+1) {
				t.Fatalf("late data on source %d after claim %t failed to withdraw", i, after)
			}
			if v := p.stageShortExploration(e, f, x, now, nil); v.shortOffer != nil || v.shortBudget != nil {
				t.Fatal("withdrawn source offered again")
			}
			if next.shortBudget.Reserved[2] != 1 {
				t.Fatal("resurrected debit")
			}
		}
	}
}

// This sample represents the original native interval measured while
// waiting for an encrypted reply. No business outcome is asserted.
func retryAfterHello(t *testing.T) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome, chan struct{}) {
	t.Helper()
	p, e, f, x := heldOpening(t)
	f.learner = p
	yes := true
	f.lease.private.binding.Permissions.Hedge = &yes
	policy := &p.collection.private.planning.Behavior
	policy.MaxParallelAttempts = 2
	policy.FallbackPermissions.AllowHedge = true
	x.Kind = "transport_progress"
	x.Windows[0].Terminal = false
	x.Selection.ActualAttemptLane = "tls_hello_race"
	e.responseStarts = e.responseStarts[1:]
	s := &e.responseStarts[0]
	s.StartedAtUnixMS -= 2000
	s.ObservedAtUnixMS -= 2000
	f.facts.StartedAtUnixMS = s.StartedAtUnixMS
	f.facts.StartedUnixNS = s.StartedAtUnixMS * 1_000_000
	done := make(chan struct{})
	s.postHelloCancel = done
	s.postHelloBlocked = 8500 * time.Millisecond
	e.lastTLSHelloRace = &RuntimeEnhancementTLSHelloRace{PrimaryCandidateIdentity: "US", SecondaryCandidateIdentity: "DIRECT", WinnerCandidateIdentity: "US", WinnerAttemptID: s.AttemptID, ClientHelloToServerHelloUS: 80000, ObservedAtUnixMS: s.ObservedAtUnixMS}
	return p, e, f, x, done
}

func TestPostHelloRetryStrictEvidence(t *testing.T) {
	for _, mode := range []string{"active", "winner second", "late data", "caller close", "short", "unrelated", "unmeasured", "other peer", "another delivery", "not raced", "not authorized", "download", "progress", "stale", "budget", "duplicate", "too long", "clock drift", "claimed"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x, done := retryAfterHello(t)
			now := x.ObservedAtUnixMS
			s, r := &e.responseStarts[0], e.lastTLSHelloRace
			switch mode {
			case "winner second":
				r.PrimaryCandidateIdentity, r.SecondaryCandidateIdentity = r.SecondaryCandidateIdentity, r.PrimaryCandidateIdentity
			case "late data":
				close(done)
			case "caller close":
				s.postHelloCancel = nil
			case "short":
				s.postHelloBlocked = 7999 * time.Millisecond
			case "too long":
				s.postHelloBlocked = 16 * time.Second
			case "clock drift":
				s.ObservedAtUnixMS += 3000
			case "unrelated":
				r.WinnerAttemptID = "unrelated"
			case "unmeasured":
				r.ClientHelloToServerHelloUS = 0
			case "other peer":
				r.SecondaryCandidateIdentity = "HK"
			case "another delivery":
				s.ShortExchangeMS = 2
			case "not raced":
				x.Selection.ActualAttemptLane = "rank_selected"
			case "not authorized":
				f.lease.private.binding.Permissions.Hedge = nil
			case "download":
				s.PayloadMS = 300
			case "progress":
				s.InitialDataMS = 20
			case "stale":
				now += observationFreshnessMS + 1
			case "budget":
				e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now, Reserved: []uint16{0, 0, 1}}
			case "duplicate":
				e.responseStarts = append(e.responseStarts, *s)
			}
			fresh := p.stageShortExploration(e, f, x, now, nil)
			o := fresh.shortOffer
			if mode != "active" && mode != "winner second" && mode != "claimed" {
				if o != nil || fresh.shortBudget != e.shortBudget {
					t.Fatal("invalid retry")
				}
				return
			}
			if o == nil || !o.retryOnly || !o.postHello || o.candidate != "DIRECT" || o.waits[1] != done || fresh.shortBudget.Reserved[2] != 1 {
				t.Fatal("missing live retry")
			}
			ticket := &runtimeScopedSelectionTicket{learner: p, lease: f.lease, captures: map[string]runtimeScopedNativeChainCapture{"US": s.chain}}
			if !ticket.waitingSourceCurrent(&fresh, o, now) || ticket.waitingSourceCurrent(&fresh, o, now+observationFreshnessMS+1) {
				t.Fatal("not bound to this immediate demand")
			}
			if mode == "claimed" {
				if !o.claim(context.Background(), now) || o.claim(context.Background(), now) {
					t.Fatal("one-shot trial reused")
				}
				fresh.shortAttempt = shortAttemptState{offer: o, terminal: true, answered: true, shortReply: true, postHelloReply: true, at: now}
				if ticket.postHelloReply(&fresh, now, now) != nil {
					t.Fatal("one wait persisted a preference")
				}
			}
			close(done)
			if ticket.waitingSourceCurrent(&fresh, o, now) || o.claim(context.Background(), now) {
				t.Fatal("late response failed to veto")
			}
		})
	}
}

func TestPostHelloRetryDelayedDemandKeepsOriginalDebit(t *testing.T) {
	for _, spent := range []bool{true, false} {
		p, e, f, x, _ := retryAfterHello(t)
		now := x.ObservedAtUnixMS
		e = p.stageShortExploration(e, f, x, now, nil)
		first := e.shortOffer
		if first == nil || spent && !first.claim(context.Background(), now) {
			t.Fatal("missing first debit")
		}
		start := now + 4300
		if e.awaitingShortResult(start) && !spent {
			t.Fatal("expired demand stayed active")
		}
		reply := RuntimeEnhancementResponseStartTiming{AttemptID: "next", CandidateIdentity: "US", StartedAtUnixMS: start, FinishedAtUnixMS: start + 120, Elapsed: 120 * time.Millisecond, chain: e.responseStarts[0].chain}
		e.snapshot.Limits.TTLMS = 60000
		e.retainResponseStart(reply, x.Query, start+125)
		done := make(chan struct{})
		reply.postHelloCancel = done
		reply.postHelloClosed = start + 9000
		reply.postHelloBlocked = 8500 * time.Millisecond
		e.retainResponseStart(reply, x.Query, reply.postHelloClosed)
		x.AttemptID = reply.AttemptID
		x.ObservedAtUnixMS = reply.postHelloClosed
		out := e.offerAfterHello(f, x, e.responseStarts, x.ObservedAtUnixMS, x.ObservedAtUnixMS+60000)
		if out.shortBudget != e.shortBudget || out.shortBudget.Reserved[2] != 1 {
			t.Fatal("changed debit")
		}
		if spent {
			if out.shortOffer != nil {
				t.Fatal("claimed credit reused")
			}
		} else if out.shortOffer == nil || out.shortOffer.retryOnly || out.shortOffer.waits[1] != done || first.claim(context.Background(), x.ObservedAtUnixMS) {
			t.Fatal("second wait did not supersede stale request")
		}
	}
}

func TestPostHelloShortRetryUsesDistinctRevocableWaits(t *testing.T) {
	for _, mode := range []string{"ready", "first race", "single", "late", "overlap", "same socket", "same veto", "too short", "different duration", "body", "trial", "revoke", "other path", "older wait", "slow retry", "lost race", "not authorized"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x, lastCancel := retryAfterHello(t)
			now := x.ObservedAtUnixMS
			firstCancel := make(chan struct{})
			last := e.responseStarts[0]
			last.StartedAtUnixMS, last.ObservedAtUnixMS, last.postHelloBlocked = now-3200, now-3080, 3*time.Second
			first := last
			first.AttemptID, first.postHelloCancel = "first", firstCancel
			first.StartedAtUnixMS, first.ObservedAtUnixMS, first.postHelloClosed = now-6600, now-6480, now-3400
			e.lastTLSHelloRace.ObservedAtUnixMS = last.ObservedAtUnixMS
			f.facts.StartedAtUnixMS, f.facts.StartedUnixNS = last.StartedAtUnixMS, last.StartedAtUnixMS*1_000_000
			switch mode {
			case "first race":
				e.lastTLSHelloRace.WinnerAttemptID, e.lastTLSHelloRace.ObservedAtUnixMS = first.AttemptID, first.ObservedAtUnixMS
				x.Selection.ActualAttemptLane = "rank_selected"
			case "overlap":
				first.postHelloClosed = last.StartedAtUnixMS
			case "same socket":
				first.AttemptID = last.AttemptID
			case "same veto":
				first.postHelloCancel = lastCancel
			case "too short":
				first.postHelloBlocked = postHelloWatchMin - time.Millisecond
			case "different duration":
				first.postHelloBlocked = postHelloWatchMin
				last.postHelloBlocked += time.Millisecond
			case "body":
				first.InitialDataMS = 23
			case "trial":
				first.explored = true
			case "late":
				close(firstCancel)
			case "revoke":
				close(lastCancel)
			case "other path":
				first.CandidateIdentity = "DIRECT"
			case "older wait":
				first.StartedAtUnixMS -= 3500
				first.ObservedAtUnixMS -= 3500
				first.postHelloClosed -= 3500
			case "slow retry":
				now += observationFreshnessMS + 1
			case "lost race":
				e.lastTLSHelloRace.WinnerAttemptID = "unrelated"
			case "not authorized":
				f.lease.private.binding.Permissions.Hedge = nil
			}
			e.responseStarts = []runtimeScopedResponseStart{last, first}
			if mode == "single" {
				e.responseStarts = e.responseStarts[:1]
			}
			fresh := p.stageShortExploration(e, f, x, now, nil)
			if mode != "ready" && mode != "first race" {
				if fresh.shortOffer != nil || fresh.shortBudget != nil {
					t.Fatal("insufficient proof earned a turn")
				}
				return
			}
			o := fresh.shortOffer
			if o == nil || !o.retryOnly || !o.postHello || o.waits[0] != firstCancel || o.waits[1] != lastCancel || o.candidate != "DIRECT" {
				t.Fatal("missing one authorized trial", o)
			}
			ticket := &runtimeScopedSelectionTicket{learner: p, lease: f.lease, captures: map[string]runtimeScopedNativeChainCapture{"US": last.chain}}
			if !ticket.waitingSourceCurrent(&fresh, o, now) {
				t.Fatal("admission failed")
			}
			if mode == "ready" {
				close(firstCancel)
			} else {
				close(lastCancel)
			}
			if ticket.waitingSourceCurrent(&fresh, o, now) || o.claim(t.Context(), now) {
				t.Fatal("late reply did not revoke offer")
			}
		})
	}
}

func TestPostHelloNoTimingLeadFromBlockedHandshakes(t *testing.T) {
	for _, mode := range []string{"held", "short pair", "parallel pair", "late", "single short", "real exchange", "real block"} {
		t.Run(mode, func(t *testing.T) {
			samples := shortChangeSamples(t, "path", 80000, 10, 11, 9, 10, 11)
			stop := make(chan struct{})
			samples[0].postHelloClosed, samples[0].postHelloCancel, samples[0].postHelloBlocked = 88100, stop, 8*time.Second
			for i := 1; i < len(samples); i++ {
				samples[i].StartedAtUnixMS += 9000
				samples[i].ObservedAtUnixMS += 9000
				if mode == "real exchange" {
					samples[i].ShortExchangeMS = 40
					samples[i].shortObserved = samples[i].StartedAtUnixMS + 40
				}
				if mode == "real block" {
					samples[i].InitialDataMS = 80
				}
			}
			want := uint32(4)
			switch mode {
			case "held":
				want = 0
			case "short pair", "parallel pair":
				samples[0].postHelloClosed, samples[0].postHelloBlocked = 83100, 3*time.Second
				samples[1].postHelloClosed, samples[1].postHelloBlocked, samples[1].postHelloCancel = 92600, 3*time.Second, make(chan struct{})
				want = 0
				if mode == "parallel pair" {
					samples[1].StartedAtUnixMS = 80500
					samples[1].ObservedAtUnixMS = 80511
					samples[1].postHelloClosed = 83600
					want = 3
				}
			case "single short":
				samples[0].postHelloBlocked = 3 * time.Second
			case "late":
				close(stop)
			}
			e := runtimeEnhancementTargetLearningEntry{responseStarts: samples}
			row := routing.ScopedNativeRankHealth{Identity: "path"}
			projectResponseTiming(e, 94000, 94500, &row, &RuntimeEnhancementTargetHealth{ValidUntilUnixMS: 99000})
			if row.Health.ResponseStartSampleCount != want || len(samples) != 5 || samples[0].postHelloCancel != stop || samples[4].ElapsedMS != 11 {
				t.Fatal("wrong timing projection or mutable history", row.Health)
			}
		})
	}
}
