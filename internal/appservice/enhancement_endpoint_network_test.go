package appservice

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func networkOpeningFixture(t *testing.T, direct bool, mode string) (*siblingFixture, []runtimeEnhancementLearningKey) {
	t.Helper()
	f, keys := mappedNameFixture(t, direct, "assets.customer.com")
	st := f.ticket.private
	q := &st.facts.Query
	q.Target.Identity.Port = 80
	if mode == "tls" {
		q.Target.Identity.Port = 443
	}
	st.key.Target = q.Target.Identity
	f.in.MatchKey, _ = routing.RoutePlanTargetMatchKey(st.key.Target)
	v := st.learner.cache.view.Load()
	v.baseline = new(trialBaseline)
	base, other := q.Candidates[0], q.Candidates[len(q.Candidates)-1]
	var peers []runtimeEnhancementLearningKey
	for i := range 4 {
		e := v.entries[keys[i%len(keys)]]
		k := st.key
		k.Target.Value = fmt.Sprintf("cdn.peer%d.com", i)
		if mode == "repeat domain" {
			k.Target.Value = fmt.Sprintf("cdn%d.peer.com", i)
		}
		if mode == "tenant" && i == 0 {
			k.Target.Value = "tenant.github.io"
		}
		at := st.issued - 5000 + int64(i)*1080
		if mode == "one burst" {
			at = st.issued - 5000
		}
		if mode == "other dns" && i == 0 {
			k.DNSContextID += "x"
		}
		until := at + 12000
		d := *e.recentDelivery
		d.started, d.until, d.attempt = at+750, until, k.Target.Value
		d.upper, d.lower = 45, 710
		if mode == "conflict" && i == 1 {
			d.upper = 670
		}
		if mode == "few" && i == 1 {
			d.upper = 350
		}
		e.recentDelivery = &d
		o := &runtimeShortExplorationOffer{until: until}
		o.claimedAt.Store(at + 740)
		e.shortOffer = o
		e.shortAttempt = shortAttemptState{id: d.attempt, offer: o, at: at + 795, terminal: true, answered: true, shortReply: true}
		e.completedPassive = &runtimeCompletedPassiveHealth{}
		for j, c := range []routing.ScopedNativeRankCandidate{base, other} {
			start, end, first, id := at, at+720, d.lower, "base-"+k.Target.Value
			if j == 1 {
				start, end, first, id = d.started, e.shortAttempt.at, 45, d.attempt
			}
			r := runtimeScopedResponseStart{mappedName: true, StartedAtUnixMS: start, ObservedAtUnixMS: start + int64(first), interactionEnd: end, ElapsedMS: first, ValidUntilUnixMS: until, AttemptID: id, CandidateIdentity: c.Identity, interactionFamily: "ipv4", interactionOriginal: base.Identity, explored: j == 1}
			e.completedPassive.responseStarts = append(e.completedPassive.responseStarts, r)
			if mode == "missing receipt" && j == 1 && i == 0 {
				continue
			}
			v.baseline.add(trialPath{trialScopeFor(k, *q), c}, trialDelivery{k.Target.Value, id, end, until, first, uint32(end - start)})
		}
		if mode == "withdrawn" && i == 0 {
			e.nativeAuthenticated = false
		}
		if mode == "reordered" {
			e.candidates = append([]routing.ScopedNativeRankCandidate(nil), q.Candidates...)
			e.candidates[0], e.candidates[len(q.Candidates)-1] = e.candidates[len(q.Candidates)-1], e.candidates[0]
		}
		v.entries[k] = e
		peers = append(peers, k)
	}
	if mode == "disabled" {
		no := false
		st.lease.private.binding.Permissions.Hedge = &no
	}
	if mode == "existing" {
		v.entries[st.key] = runtimeEnhancementTargetLearningEntry{}
	}
	return f, peers
}

func TestNetworkOpeningAdmitsOneCurrentComparison(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, mode := range []string{"ok", "tls", "repeat domain", "tenant", "one burst", "other dns", "conflict", "few", "missing receipt", "withdrawn", "disabled", "reordered", "existing"} {
			t.Run(fmt.Sprintf("direct=%t/%s", direct, mode), func(t *testing.T) {
				f, peers := networkOpeningFixture(t, direct, mode)
				st := f.ticket.private
				in := f.in
				st.applyInteraction(&in, st.issued+5000)
				if mode != "ok" && mode != "reordered" {
					if in.InteractionWinner != "" || st.endpoint != nil {
						t.Fatal("crossed evidence boundary")
					}
					return
				}
				q := st.facts.Query
				if in.InteractionWinner != q.Candidates[len(q.Candidates)-1].Identity || in.InteractionAgainst != q.OriginalCandidateIdentity || st.endpoint == nil || !st.endpoint.network || !st.historyCurrent() {
					t.Fatal("missing consensus")
				}
				delete(st.learner.cache.view.Load().entries, peers[2])
				if st.historyCurrent() {
					t.Fatal("stale endorsement")
				}
			})
		}
	}
}

func TestNetworkOpeningSharedBudget(t *testing.T) {
	f, _ := networkOpeningFixture(t, true, "ok")
	st := f.ticket.private
	var count atomic.Int32
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			p := &runtimeScopedSelectionTicket{learner: st.learner, lease: st.lease, key: st.key, issued: st.issued, facts: st.facts, captures: st.captures, store: st.store}
			p.key.Target.Value = fmt.Sprintf("cold.new%d.org", i)
			p.facts.Query.Target.Identity = p.key.Target
			in := f.in
			p.applyInteraction(&in, st.issued+5000)
			if p.endpoint != nil {
				count.Add(1)
			}
		})
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal("budget", count.Load())
	}
}

func TestNetworkConfirmationOwnMaterialLead(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, mode := range []string{"ok", "marginal", "too slow", "new binding", "expired", "no hedge", "other winner", "target history", "paused", "withdrawn"} {
			t.Run(fmt.Sprintf("direct=%t/%s", direct, mode), func(t *testing.T) {
				f, peers := networkOpeningFixture(t, direct, "ok")
				st := f.ticket.private
				v := st.learner.cache.view.Load()
				st.key = peers[0]
				st.facts.Query.Target.Identity = st.key.Target
				q := st.facts.Query
				e := v.entries[st.key]
				d := e.recentDelivery
				d.quorumOnly = true
				d.lower, d.upper = 595, 401
				keys, valid := st.learner.interactionLookup(st.key, q, st.issued, false)
				if !valid {
					t.Fatal("missing exact scope")
				}
				switch mode {
				case "marginal":
					d.upper = 470
				case "too slow":
					d.upper, d.lower = 520, 1300
				case "new binding":
					st.key.Scope.SlotEpoch++
				case "expired":
					d.until = st.issued + 5000
				case "no hedge":
					no := false
					st.lease.private.binding.Permissions.Hedge = &no
				case "other winner":
					d.winner = q.OriginalCandidateIdentity
				case "target history":
					f.v.exact[keys.key] = &interactionRow{}
				case "paused":
					v.revisits = map[string]*interactionRevisit{keys.key: {pausedAt: st.issued}}
				case "withdrawn":
					e.nativeAuthenticated = false
					v.entries[st.key] = e
				}
				a, ok := st.networkAgreement(v, q.Candidates[0], d, st.issued, st.issued+5000)
				if ok != (mode == "ok") {
					t.Fatal("incorrect confidence")
				}
				if ok {
					st.confirmation = &a
					st.recentDelivery = d
					if !st.historyCurrent() {
						t.Fatal("invalid initial proof")
					}
					v.entries[peers[1]].recentDelivery.upper = 480
					if st.historyCurrent() {
						t.Fatal("stale claim")
					}
				}
			})
		}
	}
}
