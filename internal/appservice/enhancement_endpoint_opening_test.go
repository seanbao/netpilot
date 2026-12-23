package appservice

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func mappedOpeningFixture(t *testing.T, direct bool) (*siblingFixture, []runtimeEnhancementLearningKey) {
	t.Helper()
	f := newSiblingFixture(t, direct)
	st := f.ticket.private
	q := &st.facts.Query
	q.Target.Source = routing.TargetSourceDNS
	q.Target.Confidence = routing.TargetConfidenceCorroborated
	q.SpeedDestination = RuntimeSpeedPriorDestination{Family: "ipv4", OriginAddress: "8.8.8.8"}
	now := st.issued
	v := st.learner.cache.view.Load()
	v.baseline = new(trialBaseline)
	v.observedAt = now
	st.captures = make(map[string]runtimeScopedNativeChainCapture)
	for _, c := range q.Candidates {
		cap, ok := scopedNativeChainCapture(scopedChainCustodyForTest(c.Identity, 1))
		if !ok {
			t.Fatal("no chain")
		}
		st.captures[c.Identity] = cap
	}
	first, second := q.Candidates[0], q.Candidates[len(q.Candidates)-1]
	keys := make([]runtimeEnhancementLearningKey, 0, 3)
	for n, name := range []string{"a.customer.com", "b.customer.com", "c.customer.com"} {
		k := st.key
		k.Target.Value = name
		at := now - int64(3-n)*1000
		until := at + 12000
		d := &firstDelivery{winner: second.Identity, against: first.Identity, lower: 710, upper: 45, attempt: name, started: at + 750, until: until, firstChain: st.captures[first.Identity].metadata, secondChain: st.captures[second.Identity].metadata}
		o := &runtimeShortExplorationOffer{until: until}
		o.claimedAt.Store(at + 740)
		replies := []runtimeScopedResponseStart{
			{CandidateIdentity: first.Identity, mappedAddress: "8.8.8.8", interactionDNSUntil: until, StartedAtUnixMS: at, interactionEnd: at + 720},
			{CandidateIdentity: second.Identity, mappedAddress: "8.8.8.8", interactionDNSUntil: until, StartedAtUnixMS: at + 750, interactionEnd: at + 795},
		}
		v.entries[k] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, candidates: q.Candidates, shortOffer: o, recentDelivery: d, shortAttempt: shortAttemptState{id: name, offer: o, at: at + 795, terminal: true, shortReply: true}, completedPassive: &runtimeCompletedPassiveHealth{responseStarts: replies}}
		v.baseline.add(trialPath{trialScopeFor(k, *q), first}, trialDelivery{target: name, attempt: name, end: at + 720, until: until, first: 710, whole: 720})
		keys = append(keys, k)
	}
	return f, keys
}

func TestMappedOpeningProof(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, which := range []string{"agrees", "origin changed", "insufficient", "overlap", "weak", "different family", "new owner", "fake", "incomplete", "conflict", "explicit", "expired", "other generation", "new exact", "revoked", "alias", "after clear"} {
			t.Run(fmt.Sprintf("DIRECT=%t/%s", direct, which), func(t *testing.T) {
				f, keys := mappedOpeningFixture(t, direct)
				st := f.ticket.private
				v := st.learner.cache.view.Load()
				q := &st.facts.Query
				e := v.entries[keys[1]]
				switch which {
				case "origin changed":
					e.completedPassive.responseStarts[1].mappedAddress = "1.1.1.1"
				case "insufficient":
					delete(v.entries, keys[2])
				case "overlap":
					e.completedPassive.responseStarts[0].StartedAtUnixMS -= 500
				case "weak":
					e.recentDelivery.lower = 120
				case "different family":
					q.SpeedDestination.Family = "ipv6"
				case "new owner":
					st.key.DNSContextID = "new"
				case "fake":
					q.SpeedDestination.FakeIP = true
				case "incomplete":
					e.completedPassive.responseStarts[0].mappedAddress = ""
				case "conflict":
					e.recentDelivery.winner = q.OriginalCandidateIdentity
				case "explicit":
					q.Target.Source = routing.TargetSourceExplicit
				case "expired":
					e.completedPassive.responseStarts[1].interactionDNSUntil = st.issued + 5000
				case "other generation":
					e.recentDelivery.firstChain.AdapterChain = []string{"new"}
				case "new exact":
					v.entries[st.key] = e
				case "revoked":
					e.nativeAuthenticated = false
					v.entries[keys[1]] = e
				case "alias":
					q.SpeedDestination.TerminalCNAME = "edge.customer.com"
				}
				in := f.in
				st.applyInteraction(&in, st.issued+5000)
				if which != "agrees" && which != "after clear" {
					if in.InteractionWinner != "" || st.endpoint != nil {
						t.Fatalf("unwarranted %s", in.InteractionWinner)
					}
					return
				}
				if in.InteractionWinner != q.Candidates[len(q.Candidates)-1].Identity || st.endpoint == nil || !st.historyCurrent() || in.ValidUntilUnixMS != st.issued+9000 {
					t.Fatalf("missing corroboration %q current=%t deadline=%d", in.InteractionWinner, st.historyCurrent(), in.ValidUntilUnixMS-st.issued)
				}
				if which == "after clear" {
					delete(v.entries, keys[0])
					if st.historyCurrent() {
						t.Fatal("cleared endorsement survived")
					}
				}
			})
		}
	}
}

func TestMappedOpeningSingleUse(t *testing.T) {
	f, _ := mappedOpeningFixture(t, true)
	st := f.ticket.private
	var wins atomic.Int32
	var group sync.WaitGroup
	for range 24 {
		group.Go(func() {
			p := &runtimeScopedSelectionTicket{learner: st.learner, lease: st.lease, key: st.key, issued: st.issued, facts: st.facts, captures: st.captures}
			in := f.in
			p.applyInteraction(&in, st.issued+5000)
			if p.endpoint != nil {
				wins.Add(1)
			}
		})
	}
	group.Wait()
	if got := wins.Load(); got != 1 {
		t.Fatalf("concurrent claims %d", got)
	}
}

// A mapped address can serve hundreds of unrelated tenants. Even unanimous
// live measurements cannot turn the suffix, the port, or an old grant into
// a common origin.
func TestMappedOpeningBoundaries(t *testing.T) {
	for _, stop := range []string{"private suffix", "public suffix", "other parent", "different port", "different rule", "expired mapping", "other underlay", "withdrawn grant", "persisted conflict", "counterexample after ranking"} {
		t.Run(stop, func(t *testing.T) {
			f, keys := mappedOpeningFixture(t, true)
			st := f.ticket.private
			v := st.learner.cache.view.Load()
			q := &st.facts.Query
			switch stop {
			case "private suffix", "public suffix", "other parent":
				parent := map[string]string{"private suffix": "github.io", "public suffix": "co.uk", "other parent": "assets.customer.com"}[stop]
				if stop != "other parent" {
					st.key.Target.Value = "unseen." + parent
					q.Target.Identity = st.key.Target
				}
				v.baseline = new(trialBaseline)
				for i, k := range keys {
					k.Target.Value = fmt.Sprintf("peer%d.%s", i, parent)
					v.entries[k] = v.entries[keys[i]]
					v.baseline.add(trialPath{trialScopeFor(k, *q), q.Candidates[0]}, trialDelivery{target: k.Target.Value, attempt: k.Target.Value, end: st.issued - 100, until: st.issued + 60000, first: 710, whole: 720})
				}
			case "different port":
				st.key.Target.Port = 80
				q.Target.Identity = st.key.Target
			case "different rule":
				st.key.RuleFingerprint = speedPriorHash("changed")
				q.RuleFingerprint = st.key.RuleFingerprint
			case "other underlay":
				st.key.Scope.Network.Generation++
			case "withdrawn grant":
				no := false
				st.lease.private.binding.Permissions.DirectToProxy = &no
			case "expired mapping":
				q.Target.DNSValidUntilUnixMS = st.issued + 5000
			case "persisted conflict":
				r := f.v.related[f.keys.service][2]
				r.winner, r.other = r.other, r.winner
			}
			in := f.in
			st.applyInteraction(&in, st.issued+5000)
			if stop == "counterexample after ranking" {
				if !st.historyCurrent() || st.endpoint == nil {
					t.Fatal("initial prediction not admitted")
				}
				v.entries[st.key] = v.entries[keys[0]]
				if st.historyCurrent() {
					t.Fatal("exact evidence arrived but did not take precedence")
				}
			} else if in.InteractionWinner != "" || st.endpoint != nil {
				t.Fatal("crossed boundary", stop)
			}
		})
	}
}
