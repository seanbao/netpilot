package appservice

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Reuse the real scoped fixture, but replace the real-IP witnesses with
// closed current-name receipts. Neither endpoint nor grant is invented by
// the new target; all three siblings must have exercised both paths.
func mappedNameFixture(t *testing.T, direct bool, parent string) (*siblingFixture, []runtimeEnhancementLearningKey) {
	t.Helper()
	f, keys := mappedOpeningFixture(t, direct)
	st := f.ticket.private
	v := st.learner.cache.view.Load()
	q := &st.facts.Query
	q.SpeedDestination = RuntimeSpeedPriorDestination{FakeIP: true, Family: "ipv4"}
	q.Target.Source, q.Target.Confidence, q.Target.DNSValidUntilUnixMS = routing.TargetSourceFakeIP, routing.TargetConfidenceCurrentMapping, 0
	st.key.Target.Value = "new." + parent
	q.Target.Identity = st.key.Target
	v.baseline = new(trialBaseline)
	for i, k := range keys {
		e := v.entries[k]
		delete(v.entries, k)
		k.Target.Value = fmt.Sprintf("peer%d.%s", i, parent)
		keys[i] = k
		for j := range e.completedPassive.responseStarts {
			r := &e.completedPassive.responseStarts[j]
			r.mappedAddress, r.interactionDNSUntil, r.mappedName = "", 0, true
			id := e.candidateIndex(r.CandidateIdentity)
			v.baseline.add(trialPath{trialScopeFor(k, *q), q.Candidates[id]}, trialDelivery{target: k.Target.Value, attempt: r.AttemptID, end: r.interactionEnd, until: e.recentDelivery.until, first: 40, whole: uint32(r.interactionEnd - r.StartedAtUnixMS)})
		}
		v.entries[k] = e
	}
	return f, keys
}

func TestMappedNameFirstAdmission(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, mode := range []string{"valid", "parent", "root siblings", "shared tenants", "shared subdomains", "implicit", "wrong grant", "other DNS", "new network", "unstable", "mixed", "overlap", "weak pair", "weak aggregate", "late", "missing", "contradiction", "serial override", "family", "expired", "guessed endpoint", "new result", "same budget", "evicted challenger", "late conflict", "quorum only"} {
			t.Run(fmt.Sprintf("direct=%t/%s", direct, mode), func(t *testing.T) {
				parent := "static.customer.com"
				switch mode {
				case "root siblings":
					parent = "customer.com"
				case "shared tenants":
					parent = "github.io"
				case "shared subdomains":
					parent = "cdn.tenant.github.io"
				}
				f, keys := mappedNameFixture(t, direct, parent)
				st := f.ticket.private
				v := st.learner.cache.view.Load()
				q := &st.facts.Query
				e := v.entries[keys[1]]
				in := f.in
				switch mode {
				case "parent":
					st.key.Target.Value = "new.assets.customer.com"
					q.Target.Identity = st.key.Target
				case "implicit":
					q.Target.Source = routing.TargetSourceExplicit
				case "wrong grant":
					st.key.Scope.SlotEpoch++
				case "other DNS":
					st.key.DNSContextID = "changed"
				case "new network":
					st.key.Scope.Network.Generation++
				case "unstable":
					st.key.Scope.Network.StableUnderlaySHA256 = ""
				case "mixed":
					e.completedPassive.responseStarts[1].mappedName = false
				case "overlap":
					e.completedPassive.responseStarts[0].StartedAtUnixMS -= 500
				case "weak pair":
					e.recentDelivery.upper = 200
				case "quorum only":
					e.recentDelivery.quorumOnly = true
					e.recentDelivery.upper = 155
				case "evicted challenger":
					alt := v.baseline.lookup(trialPath{trialScopeFor(st.key, *q), q.Candidates[len(q.Candidates)-1]})
					alt.samples[1].target = "other.example.org"
				case "weak aggregate":
					e.recentDelivery.lower = 1200
					e.recentDelivery.upper = 210
				case "late":
					e.recentDelivery.until = st.issued + 5000
				case "missing":
					delete(v.entries, keys[0])
				case "contradiction":
					k := st.key
					k.Target.Value = "old." + parent
					v.entries[k] = e
					c := q.Candidates[len(q.Candidates)-1]
					v.baseline.add(trialPath{trialScopeFor(k, *q), c}, trialDelivery{target: k.Target.Value, end: st.issued - 1, until: st.issued + 12000, whole: 450})
				case "serial override":
					no := false
					if direct {
						st.lease.private.binding.Permissions.DirectToProxy = &no
					} else {
						st.lease.private.binding.Permissions.ProxyToDirect = &no
					}
				case "family":
					q.SpeedDestination.Family = "ipv6"
				case "expired":
					q.Target.DNSValidUntilUnixMS = st.issued - 10
				case "guessed endpoint":
					q.SpeedDestination.OriginAddress = "8.8.8.8"
				}
				st.applyInteraction(&in, st.issued+5000)
				if mode != "valid" && mode != "new result" && mode != "same budget" && mode != "late conflict" && mode != "quorum only" {
					if st.endpoint != nil || in.InteractionWinner != "" {
						t.Fatal("borrowed unauthenticated route", in.InteractionWinner)
					}
					return
				}
				if in.InteractionWinner != q.Candidates[len(q.Candidates)-1].Identity || st.endpoint == nil || !st.historyCurrent() {
					t.Fatalf("no qualified choice %q", in.InteractionWinner)
				}
				if mode == "new result" {
					e.completedPassive.responseStarts[0].mappedName = false
					if st.historyCurrent() {
						t.Fatal("survived loss of evidence")
					}
				}
				if mode == "late conflict" {
					k := st.key
					k.Target.Value = "slower." + parent
					v.entries[k] = e
					v.baseline.add(trialPath{trialScopeFor(k, *q), q.Candidates[len(q.Candidates)-1]}, trialDelivery{target: k.Target.Value, end: st.issued - 1, until: st.issued + 10000, whole: 300})
					if st.historyCurrent() {
						t.Fatal("late loss failed to veto pending admission")
					}
				}
				if mode == "same budget" {
					if st.claimNamePrediction(st.relatedHint.keys.service) {
						t.Fatal("speculation after unconfirmed selection")
					}
				}
			})
		}
	}
}

func TestMappedNameFirstBudget(t *testing.T) {
	f, _ := mappedNameFixture(t, false, "static.customer.com")
	st := f.ticket.private
	var wins atomic.Int32
	var group sync.WaitGroup
	for i := range 24 {
		group.Go(func() {
			x := &runtimeScopedSelectionTicket{store: st.store, learner: st.learner, lease: st.lease, key: st.key, issued: st.issued, facts: st.facts, captures: st.captures}
			x.key.Target.Value = fmt.Sprintf("parallel%d.static.customer.com", i)
			x.facts.Query.Target.Identity = x.key.Target
			in := f.in
			x.applyInteraction(&in, st.issued+5000)
			if x.endpoint != nil {
				wins.Add(1)
			}
		})
	}
	group.Wait()
	if n := wins.Load(); n != 1 {
		t.Fatal("concurrent first choices", n)
	}
}
