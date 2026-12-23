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
