package appservice

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type siblingFixture struct {
	ticket *RuntimeEnhancementTargetSelectionTicket
	in     routing.ScopedNativeRankInput
	v      *interactionView
	keys   interactionKeys
}

func newSiblingFixture(t *testing.T, direct bool) *siblingFixture {
	t.Helper()
	makeFixture := shortExplorationFixture
	if direct {
		makeFixture = directShortFixture
	}
	p, _, flow, x := makeFixture(t)
	q, now := x.Query, x.ObservedAtUnixMS
	q.Target.Identity = routing.TargetIdentity{Kind: routing.TargetDomain, Value: "unseen.customer.com", Family: routing.TargetFamilyAny, Protocol: routing.TargetTCP, Port: 443}
	q.Target.DNSValidUntilUnixMS = now + 60000
	q.SpeedDestination = RuntimeSpeedPriorDestination{Family: "ipv4", TerminalCNAME: "edge.customer.com"}
	p.collection.private.catalog.NativeRules[0].RuleDescriptorKnown = true
	p.collection.private.planning.Behavior.MaxParallelAttempts = 2
	p.collection.private.planning.Behavior.FallbackPermissions.AllowHedge = true
	yes := true
	flow.lease.private.binding.Permissions.Hedge = &yes
	for i := range q.Candidates {
		q.Candidates[i].SemanticSHA256 = speedPriorHash(i)
	}
	k := runtimeEnhancementLearningKey{DNSContextID: "dns", Target: q.Target.Identity, RuleSpace: q.RuleSpace, RuleFingerprint: q.RuleFingerprint,
		BindingOrdinal: q.BindingOrdinal, OriginalAdapter: q.OriginalAdapter, RuleProviderSemanticSHA256: q.RuleProviderSemanticSHA256}
	k.Scope = runtimeEnhancementLearningScopeKey{ProfileID: p.profile.ID, Lineage: "lineage", ConfigurationRevision: speedPriorHash("config"),
		RecordSHA256: speedPriorHash("grant"), Network: p.network}
	k.Scope.Network.DNSEpoch = 1
	k.Scope.Network.IPv4Available = true
	k.Scope.Network.StableUnderlaySHA256 = speedPriorHash("network")
	keys, ok := p.interactionLookup(k, q, now, true)
	if !ok || keys.service == "" || keys.alias == "" {
		t.Fatal("missing scope")
	}
	v := emptyInteractionView()
	for j, host := range []string{"a.customer.com", "b.customer.com", "c.customer.com"} {
		child, q2 := k, q
		child.Target.Value = host
		q2.Target.Identity = child.Target
		key, valid := p.interactionLookup(child, q2, now, true)
		if !valid || key.service != keys.service || key.key == keys.key || key.alias != keys.alias {
			t.Fatal("wrong sibling")
		}
		r := testInteractionRow(j, now-int64(j+1)*2000)
		r.interactionKeys = key
		r.winner, r.other = q.Candidates[len(q.Candidates)-1].SemanticSHA256, q.Candidates[0].SemanticSHA256
		if !r.valid() {
			t.Fatal("bad fixture")
		}
		v.add(&r)
	}
	p.core = &sqliteCoreStateStore{}
	p.core.interactions.Store(v)
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}})
	st := &runtimeScopedSelectionTicket{learner: p, lease: flow.lease, key: k, issued: now, until: now + 15000, store: p.selectionStore(),
		facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
	w := &RuntimeEnhancementTargetSelectionTicket{private: st}
	st.store.tickets[0].Store(w)
	match, _ := routing.RoutePlanTargetMatchKey(k.Target)
	in := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 15000, MatchKey: match, Network: p.network,
		ColdOriginalIdentity: q.OriginalCandidateIdentity, ProfileFallbackProtocol: routing.TargetTCP}
	return &siblingFixture{w, in, v, keys}
}

func (f *siblingFixture) rank(t *testing.T) {
	t.Helper()
	st := f.ticket.private
	q := st.facts.Query
	ranker, err := st.learner.candidateRanker(q.Candidates, true)
	if err != nil {
		t.Fatal(err)
	}
	cold := f.in
	cold.FastOpening = true
	old, err := ranker.Rank(cold)
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := st.rankWithMeasurements(t.Context(), ranker, f.in, RuntimeEnhancementTargetHealth{}, selectionEvidence{through: st.issued + 5000, unseen: true})
	if err != nil {
		t.Fatal(err)
	}
	st.ranked = r
	if !slices.Equal(r.OrderedCandidateIdentities, old.OrderedCandidateIdentities) || r.Plan.ValidUntilUnixMS != old.Plan.ValidUntilUnixMS ||
		r.Plan.HedgeDelayMS != routing.OpeningHedgeDelayMS || old.Plan.HedgeDelayMS != r.Plan.HedgeDelayMS || r.Plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred ||
		st.opening == nil || st.siblingTiming == nil {
		t.Fatalf("cold suggestion changed the plan or was absent: %+v", r.Plan)
	}
	if yes, _ := f.ticket.SiblingTLSOpening(); yes {
		t.Fatal("unclaimed TLS opening")
	}
	st.raceCandidates.Store(2)
	if yes, trial := f.ticket.SiblingTLSOpening(); !yes || trial != (st.siblingTiming.corroborated && siblingTimingStage == "pilot" || siblingTrial(f.keys.key, siblingTimingStage)) {
		t.Fatal("qualified branch missed")
	}
}

func TestSiblingOpeningRequiresActualPairAndCurrentHistory(t *testing.T) {
	for _, direct := range []bool{false, true} {
		name := "proxy"
		if direct {
			name = "direct"
		}
		for _, which := range []string{"closed", "expired", "clock rollback", "plain", "consumed", "replacement", "normal timer", "new exact", "withdrawn", "unrelated", "competing child"} {
			t.Run(name+"/"+which, func(t *testing.T) {
				f := newSiblingFixture(t, direct)
				f.rank(t)
				st := f.ticket.private
				c := interactionChanges{before: f.v}
				switch which {
				case "closed":
					st.retired.Store(true)
				case "expired":
					st.siblingTiming.until = st.issued
				case "clock rollback":
					st.learner.clock = func() time.Time { return time.UnixMilli(st.issued - 1) }
				case "plain":
					f.ticket.NoteNonTLSOpening()
				case "consumed":
					st.consumed.Store(true)
				case "replacement":
					st.ranked.OrderedCandidateIdentities[1] = "different"
				case "normal timer":
					st.ranked.Plan.HedgeDelayMS = 50
				case "new exact", "unrelated", "competing child":
					r := testInteractionRow(66, st.issued)
					if which != "unrelated" {
						r.interactionKeys = f.keys
						if which == "competing child" {
							r.target = speedPriorHash("other")
							r.key = speedPriorHash("different")
						}
					}
					c.mutable().add(&r)
				case "withdrawn":
					c.mutable().remove(f.v.related[f.keys.service][1].key)
				}
				if c.next != nil {
					st.learner.core.interactions.Store(c.next)
				}
				if yes, pilot := f.ticket.SiblingTLSOpening(); yes != (which == "unrelated") || pilot && !yes {
					t.Fatal("unexpected suggestion", yes, pilot)
				}
				if !st.historyCurrent() {
					t.Fatal("optional comparison invalidated the original route")
				}
			})
		}
	}
}

func TestSiblingTimingAbstains(t *testing.T) {
	for _, scenario := range []string{"two", "near expiry", "one burst", "not decisive", "wrong pair", "conflict", "alias conflict", "alias only", "private tenant", "clock drift", "exact counterexample", "network", "grant", "configuration", "port", "family", "branch changed", "no hedge", "no direction", "non-match", "live measurements", "bulk", "UDP", "IP", "bounded"} {
		t.Run(scenario, func(t *testing.T) {
			f := newSiblingFixture(t, false)
			st, in, keys := f.ticket.private, &f.in, f.keys
			q := &st.facts.Query
			r := f.v.related[keys.service][0]
			no := false
			switch scenario {
			case "two":
				f.v.remove(r.key)
			case "near expiry":
				r.first = st.issued - 3600000 + 5000
			case "one burst":
				for _, child := range f.v.related[keys.service] {
					child.first = st.issued - 10000
				}
			case "not decisive":
				r.slowLower = 91
			case "wrong pair":
				r.other = speedPriorHash("unknown")
			case "conflict", "alias conflict":
				r.winner, r.other = r.other, r.winner
				if scenario == "alias conflict" {
					f.v.remove(r.key)
					extra := *r
					extra.key = speedPriorHash("extra")
					extra.target = speedPriorHash("extra-host")
					extra.winner, extra.other = extra.other, extra.winner
					f.v.add(&extra)
					r.service = speedPriorHash("other-service")
					f.v.add(r)
				}
			case "alias only":
				delete(f.v.related, keys.service)
			case "private tenant":
				q.Target.Identity.Value = "different.github.io"
				st.key.Target = q.Target.Identity
			case "clock drift":
				r.observed = st.issued + 1
			case "exact counterexample":
				exact := *r
				exact.interactionKeys = f.keys
				exact.winner, exact.other = r.other, r.winner
				f.v.add(&exact)
			case "network":
				st.key.Scope.Network.StableUnderlaySHA256 = speedPriorHash("cellular")
			case "grant":
				st.key.Scope.RecordSHA256 = speedPriorHash("other")
			case "configuration":
				st.key.Scope.ConfigurationRevision = speedPriorHash("other")
			case "port":
				q.Target.Identity.Port++
				st.key.Target = q.Target.Identity
			case "family":
				q.SpeedDestination.Family = "ipv6"
				st.key.Scope.Network.IPv6Available = true
			case "branch changed":
				q.Candidates[0].SemanticSHA256 = speedPriorHash("other")
			case "no hedge":
				st.lease.private.binding.Permissions.Hedge = &no
			case "no direction":
				st.lease.private.binding.Permissions.ProxyToDirect = &no
			case "non-match":
				in.ProfileFallbackProtocol = ""
			case "live measurements":
				in.Health = []routing.ScopedNativeRankHealth{{}}
			case "bulk":
				in.TransferComparison = &routing.TargetTransferComparison{}
			case "UDP":
				in.ProfileFallbackProtocol = routing.TargetUDP
			case "IP":
				q.Target.Identity.Kind = routing.TargetIPv4
				q.Target.Identity.Value = "8.8.8.8"
				st.key.Target = q.Target.Identity
			case "bounded":
				for len(f.v.related[keys.service]) <= maxRelatedInteractions {
					f.v.related[keys.service] = append(f.v.related[keys.service], r)
				}
			}
			st.applyInteraction(in, st.issued+5000)
			if st.siblingTiming != nil {
				t.Fatal("false timing advice")
			}
		})
	}
}

func TestSiblingTimingCohorts(t *testing.T) {
	var pilots int
	for _, digit := range "0123456789abcdef" {
		key := "sha256:" + string(digit) + strings.Repeat("b", 63)
		for _, stage := range []string{"", "observe", "other"} {
			if siblingTrial(key, stage) {
				t.Fatal(stage)
			}
		}
		if siblingTrial(key, "pilot") {
			pilots++
		}
	}
	if pilots != 2 || siblingTrial("", "pilot") {
		t.Fatal("incorrect rollout")
	}
}

func TestSiblingTimingConcurrentWithdrawal(t *testing.T) {
	f := newSiblingFixture(t, false)
	f.rank(t)
	s := f.ticket.private
	update := interactionChanges{before: f.v}
	update.mutable().remove(f.v.related[f.keys.service][0].key)
	var work sync.WaitGroup
	for range 16 {
		work.Go(func() {
			for range 250 {
				yes, trial := f.ticket.SiblingTLSOpening()
				if trial && !yes {
					t.Error("activated without a proposal")
				}
			}
		})
	}
	s.learner.core.interactions.Store(update.next)
	work.Wait()
	if yes, _ := f.ticket.SiblingTLSOpening(); yes {
		t.Fatal("stale suggestion")
	}
}

func TestStrongSiblingOnlyAdvancesOnePendingComparison(t *testing.T) {
	for _, origin := range []bool{true, false} {
		n := "proxy"
		if origin {
			n = "direct"
		}
		for _, mode := range []string{"live", "two intervals", "withdrawn", "wide spread", "weak", "early", "completed", "no plain", "control", "conflict after rank"} {
			t.Run(n+"/"+mode, func(t *testing.T) {
				f := newSiblingFixture(t, origin)
				st := f.ticket.private
				rows := f.v.related[f.keys.service]
				for _, r := range rows {
					r.slowLower, r.slowMedian = 910, 980
				}
				switch mode {
				case "two intervals":
					rows[1].first, rows[1].observed = rows[0].first, rows[0].observed
				case "wide spread":
					rows[1].slowMedian = 1500
				case "weak":
					rows[1].slowLower, rows[1].slowMedian = 170, 190
				case "control":
					previous := siblingTimingStage
					siblingTimingStage = "observe"
					t.Cleanup(func() { siblingTimingStage = previous })
				}
				f.rank(t)
				if mode != "no plain" {
					f.ticket.NoteNonTLSOpening()
				}
				if mode == "completed" {
					f.ticket.CompleteSelection()
				}
				if mode == "withdrawn" {
					f.v.remove(rows[0].key)
				}
				q := st.facts.Query
				ranker, err := st.learner.candidateRanker(q.Candidates, true)
				if err != nil {
					t.Fatal(err)
				}
				in := f.in
				in.NowUnixMS += routing.OpeningHedgeDelayMS
				if mode == "early" {
					in.NowUnixMS--
				}
				next := func(index int) *runtimeScopedSelectionTicket {
					p := &runtimeScopedSelectionTicket{slot: index, key: st.key, learner: st.learner, store: st.store, lease: st.lease,
						facts: st.facts, issued: in.NowUnixMS, until: st.until}
					w := &RuntimeEnhancementTargetSelectionTicket{private: p}
					p.store.tickets[index].Store(w)
					r, m, err := p.rankWithMeasurements(t.Context(), ranker, in, RuntimeEnhancementTargetHealth{}, selectionEvidence{through: in.NowUnixMS + 5000, unseen: true})
					if err != nil {
						t.Fatal(err)
					}
					p.ranked = r
					p.review = p.describeSelection(in, m)
					return p
				}
				p := next(1)
				if mode != "live" && mode != "conflict after rank" {
					if p.openingTrial || p.ranked.OrderedCandidateIdentities[0] != q.OriginalCandidateIdentity {
						t.Fatal("sibling changed a request without sufficient evidence", p.review)
					}
					return
				}
				if !p.openingTrial || p.ranked.OrderedCandidateIdentities[0] != q.Candidates[len(q.Candidates)-1].Identity ||
					p.review.detail != "service" || p.review.gapMS != 0 || p.relatedHint == nil || !p.historyCurrent() {
					t.Fatal("missing single paid comparison", p.review, p.ranked.Plan.ReasonCode)
				}
				if mode == "conflict after rank" {
					f.v.remove(rows[0].key)
					if p.historyCurrent() {
						t.Fatal("removed vote survived")
					}
				}
				if next(2).openingTrial {
					t.Fatal("reused an already spent turn")
				}
			})
		}
	}
}
