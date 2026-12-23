package appservice

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// The kernel-facing test exercises real HTTP/3. Here we control receipt
// timing, concurrency, consent and the lifetime of the published entry.
func quicTestCase(t *testing.T) (runtimeEnhancementTargetLearningEntry, *runtimeScopedSelectionTicket, establishedDatagram) {
	t.Helper()
	return quicTestCaseWithOrigin(t, false)
}

func quicTestCaseWithOrigin(t *testing.T, direct bool) (runtimeEnhancementTargetLearningEntry, *runtimeScopedSelectionTicket, establishedDatagram) {
	t.Helper()
	fixture := shortExplorationFixture
	if direct {
		fixture = directShortFixture
	}
	p, e, f, x := fixture(t)
	original := x.Query.OriginalCandidateIdentity
	x.Query.Target.Identity.Protocol = routing.TargetUDP
	ticket := &runtimeScopedSelectionTicket{learner: p, lease: f.lease,
		facts:    RuntimeEnhancementTargetSelectionAdmissionFacts{QUICInitial: "quic_v1_initial", QUICAddress: "8.8.8.8", Query: x.Query},
		captures: map[string]runtimeScopedNativeChainCapture{}}
	e.nativeAuthenticated = true
	for _, c := range e.candidates {
		capture, ok := scopedNativeChainCapture(scopedChainCustodyForTest(c.Identity, 1))
		if !ok {
			t.Fatal("missing capture")
		}
		ticket.captures[c.Identity] = capture
		ticket.ranked.OrderedCandidateIdentities = append(ticket.ranked.OrderedCandidateIdentities, c.Identity)
	}
	return e, ticket, establishedDatagram{admission: ticket, capture: ticket.captures[original], progress: quicProgressForTest, exchange: RuntimeEnhancementTargetDatagramExchange{
		AttemptID: "one", CandidateIdentity: original, PeerIP: "8.8.8.8", PeerPort: 443, FirstReplyElapsedMS: 235, QUICInitialAttemptCount: 1,
		QUICInitialState: "quic_v1_initial", SentBytes: 1200, ReceivedBytes: 1280, StartedAtUnixMS: x.ObservedAtUnixMS - 235, ObservedAtUnixMS: x.ObservedAtUnixMS,
	}}
}

func quicProgressForTest() (uint32, int64, bool) { return 1, 0, true }

func TestQUICWindowRequiresLiveMatchedInitial(t *testing.T) {
	e, ticket, d := quicTestCase(t)
	now := d.exchange.ObservedAtUnixMS
	for label, mutate := range map[string]func(*establishedDatagram){
		"ordinary":       func(d *establishedDatagram) { d.exchange.QUICInitialState = "non_quic" },
		"missing":        func(d *establishedDatagram) { d.admission = nil },
		"wrong version":  func(d *establishedDatagram) { d.exchange.QUICInitialState = "quic_v2_initial" },
		"different peer": func(d *establishedDatagram) { d.exchange.PeerIP = "8.8.4.4" },
		"no response":    func(d *establishedDatagram) { d.exchange.ReceivedBytes = 0 },
		"no clock":       func(d *establishedDatagram) { d.exchange.FirstReplyElapsedMS = 0 },
		"retransmitted":  func(d *establishedDatagram) { d.exchange.QUICInitialAttemptCount = 2 },
		"fallback":       func(d *establishedDatagram) { d.exchange.QUICInitialFallbackUsed = true },
		"not chosen":     func(d *establishedDatagram) { d.exchange.CandidateIdentity = "HK" },
		"fast": func(d *establishedDatagram) {
			d.exchange.FirstReplyElapsedMS = 12
			d.exchange.StartedAtUnixMS = now - 12
		},
	} {
		v := d
		mutate(&v)
		e.observeQUICResponse(&v, now+60000, now)
		if e.quic != nil {
			t.Fatal("unexpected timing", label)
		}
	}
	e.observeQUICResponse(&d, now, now)
	if e.quic != nil {
		t.Fatal("expired reply")
	}
	no := false
	yes := ticket.lease.private.binding.Permissions.ProxyToDirect
	ticket.lease.private.binding.Permissions.ProxyToDirect = &no
	e.observeQUICResponse(&d, now+60000, now)
	if e.quic != nil {
		t.Fatal("unauthorized direction")
	}
	ticket.lease.private.binding.Permissions.ProxyToDirect = yes
	e.observeQUICResponse(&d, now+60000, now)
	w := e.quic
	if w == nil || !w.current(ticket) {
		t.Fatal("missing verified initial")
	}
	ticket.facts.QUICInitial = "quic_v2_initial"
	if w.current(ticket) {
		t.Fatal("different Initial")
	}
	ticket.facts.QUICInitial = d.exchange.QUICInitialState
	ticket.facts.QUICAddress = "8.8.4.4"
	if w.current(ticket) {
		t.Fatal("different route peer")
	}
	ticket.facts.QUICAddress = d.exchange.PeerIP
	ticket.captures["US"], _ = scopedNativeChainCapture(scopedChainCustodyForTest("US", 2))
	if w.current(ticket) {
		t.Fatal("chain replacement reused timing")
	}
	e.nativeAuthenticated = false
	e.isolateUnconfirmed()
	if e.quic != nil {
		t.Fatal("lost publication retained timing")
	}
}

func TestQUICWindowBudgetAndIndependentTrials(t *testing.T) {
	e, ticket, d := quicTestCase(t)
	now := d.exchange.ObservedAtUnixMS
	until := now + 60000
	observe := func(start, end int64) {
		d.exchange.StartedAtUnixMS, d.exchange.ObservedAtUnixMS = start, end
		e.observeQUICResponse(&d, until, end)
	}
	observe(now-235, now)
	first := e.quic
	if first == nil {
		t.Fatal("no first receipt")
	}
	observe(now-1, now+234)
	if e.quic != first {
		t.Fatal("overlapping burst counted twice")
	}
	observe(now+5, now+240)
	observe(now+245, now+480)
	now += 480
	w := e.quic
	ids := ticket.ranked.OrderedCandidateIdentities
	in := routing.ScopedNativeRankInput{NowUnixMS: now}
	if id, _ := first.candidate(ticket, ids, in, now); id != "" {
		t.Fatal("mutated published history")
	}
	if id, _ := w.candidate(ticket, ids, in, until); id != "" {
		t.Fatal("setup crossed sample expiry")
	}
	if id, ttl := w.candidate(ticket, ids, in, now); id != "DIRECT" || ttl != until {
		t.Fatal("missing opposing direction", id, ttl)
	}
	in.Health = []routing.ScopedNativeRankHealth{{Identity: "DIRECT", Health: routing.PathHealth{ConsecutiveFailures: 1}}}
	if id, _ := w.candidate(ticket, ids, in, now); id != "HK" {
		t.Fatal("unhealthy alternative or group coverage", id)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if w.claim(cancelled, e, w.latest) || first.claim(t.Context(), e, first.latest) {
		t.Fatal("abandoned or superseded view spent trial")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 128 {
		wg.Go(func() {
			if w.claim(t.Context(), e, w.latest) {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("concurrent trial count", wins.Load())
	}
	observe(now+1, now+236)
	if e.quic.turn != w.turn || e.quic.claim(t.Context(), e, e.quic.latest) {
		t.Fatal("unrelated reply rearmed a claimed turn")
	}
	ticket.quicTurn = w.turn
	ticket.ranked.OrderedCandidateIdentities = []string{"DIRECT", "US", "HK"}
	d.exchange.CandidateIdentity = "DIRECT"
	d.capture = ticket.captures["DIRECT"]
	d.exchange.FirstReplyElapsedMS = 25
	observe(now+300, now+325)
	if e.quic.turn == w.turn || e.quic.spent != 1 || e.quic.turn.claimed() {
		t.Fatal("lost settled trial")
	}
	old := e.quic
	ticket.facts.QUICAddress = "8.8.4.4"
	d.exchange.PeerIP = ticket.facts.QUICAddress
	observe(now+600, now+860)
	if e.quic.spent != 1 || e.quic.turn != old.turn || len(e.quic.paths) != 1 {
		t.Fatal("peer rotation mixed timings or reset budget")
	}
	spent := *w
	spent.spent = quicTrialsPerWindow
	spent.turn = &quicComparisonTurn{}
	if id, _ := spent.candidate(ticket, ids, in, now); id != "" {
		t.Fatal("exceeded window cap")
	}
}

func TestQUICScoringRequiresIndependentComparableReplies(t *testing.T) {
	w := quicResponseWindow{paths: map[string]quicPath{}}
	ids := []string{"baseline", "backup"}
	in := routing.ScopedNativeRankInput{NowUnixMS: 5000, ValidUntilUnixMS: 9000}
	for i, id := range ids {
		in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: id, Health: routing.PathHealth{State: routing.PathHealthHealthy, EvidenceCount: 3}})
		wait := uint32(240 - i*180)
		w.paths[id] = quicPath{last: [3]quicRound{{4200, 8200, wait + 12, quicProgressForTest}, {3200, 7200, wait - 3, quicProgressForTest}, {2200, 6200, wait, quicProgressForTest}}}
	}
	if _, ok := w.comparison(in, ids[:1], 5000); ok {
		t.Fatal("ineligible alternative")
	}
	if _, ok := w.comparison(in, ids, 6200); ok {
		t.Fatal("stale proof")
	}
	r, ok := w.comparison(in, ids, 5000)
	if !ok || r.ValidUntilUnixMS != 6200 || r.Health[0].Health.ResponseStartWaitingP50MS != 240 || r.Health[1].Health.ResponseStartWaitingP50MS != 60 || slices.Equal(r.Health, in.Health) {
		t.Fatal("unbounded or missing median")
	}
	if in.Health[0].Health.ResponseStartWaitingP50MS != 0 || r.Health[0].Health.ConnectLatencyP50MS != 0 {
		t.Fatal("leaked timing into ordinary UDP or TCP")
	}
	v := w.paths["backup"]
	v.last[0].reply = 230
	w.paths["backup"] = v
	if _, ok := w.comparison(in, ids, 5000); ok {
		t.Fatal("jitter promoted a winner")
	}
}

// Exercise the real Rank and the claim, not just candidate selection. In
// particular the original US route wins a warm tie without QUIC evidence.
func TestQUICSlowWinnerRetainsOrderDuringFurtherTrials(t *testing.T) {
	for _, mode := range []string{"slow", "natural reply", "expired partial", "marginal", "prompt", "moderate", "membership denied", "retired", "failed", "out of budget", "changed view", "no setup time", "lost turn"} {
		t.Run(mode, func(t *testing.T) {
			e, ticket, d := quicTestCase(t)
			p, q := ticket.learner, ticket.facts.Query
			ticket.key.Target = q.Target.Identity
			ranker, err := p.candidateRanker(q.Candidates, false)
			if err != nil {
				t.Fatal(err)
			}
			match, err := routing.RoutePlanTargetMatchKey(q.Target.Identity)
			if err != nil {
				t.Fatal(err)
			}
			now := d.exchange.ObservedAtUnixMS
			observe := func(id string, elapsed int64, turn *quicComparisonTurn) {
				now += 1000
				ticket.quicTurn = turn
				ticket.ranked.OrderedCandidateIdentities = []string{id}
				for _, c := range q.Candidates {
					if c.Identity != id {
						ticket.ranked.OrderedCandidateIdentities = append(ticket.ranked.OrderedCandidateIdentities, c.Identity)
					}
				}
				d.exchange.AttemptID = strconv.FormatInt(now, 10)
				d.exchange.CandidateIdentity, d.capture = id, ticket.captures[id]
				d.exchange.StartedAtUnixMS, d.exchange.ObservedAtUnixMS = now-elapsed, now
				d.exchange.FirstReplyElapsedMS = uint32(elapsed)
				e.observeQUICResponse(&d, now+shortSlowRetryMS, now)
				ticket.quicTurn = nil
			}
			rank := func(scenario string) (routing.ScopedNativeRankResult, selectionMeasurement) {
				in := routing.ScopedNativeRankInput{Network: p.network, NowUnixMS: now, ValidUntilUnixMS: now + 15000, MatchKey: match,
					ProfileFallbackProtocol: routing.TargetUDP, OriginalGroup: []string{"US", "HK"}, UDPOriginalIdentity: "US", HealthObservedAtUnixMS: now}
				for _, id := range []string{"US", "DIRECT", "HK"} {
					if n := e.quic.paths[id].stats(now, now).count; n > 0 {
						in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: id, Health: routing.PathHealth{
							ContextID: p.network.OpaqueID, State: routing.PathHealthHealthy, EvidenceCount: uint32(n),
							AvailabilityConfidenceBPS: 10000, LastObservedUnixMS: e.quic.paths[id].last[0].at,
						}})
					}
				}
				if scenario == "failed" {
					in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: "HK", Health: routing.PathHealth{ContextID: p.network.OpaqueID, State: routing.PathHealthDegraded, ConsecutiveFailures: 1, LastObservedUnixMS: now}})
				}
				source := selectionEvidence{through: now + 5050, view: &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{ticket.key: e}}}
				if scenario == "changed view" {
					p.cache.view.Store(&runtimeEnhancementTargetLearningView{})
				} else {
					p.cache.view.Store(source.view)
				}
				r, m, err := ticket.rankWithMeasurements(t.Context(), ranker, in, RuntimeEnhancementTargetHealth{Health: in.Health}, source)
				if err != nil || len(r.OrderedCandidateIdentities) < 3 {
					t.Fatal("QUIC Rank", err, r)
				}
				return r, m
			}
			baseline := [3]int64{320, 320, 320}
			wait := int64(220)
			if mode == "prompt" {
				wait = 90
			}
			if mode == "moderate" {
				baseline = [3]int64{170, 180, 190}
				wait = 40
			}
			for _, elapsed := range baseline {
				observe("US", elapsed, nil)
			}
			visits := 3
			if mode == "natural reply" {
				observe("DIRECT", wait, nil)
				visits--
			}
			for range visits {
				r, m := rank("")
				if m.quicTurn != e.quic.turn || !m.quicTurn.claimed() || r.OrderedCandidateIdentities[0] != "DIRECT" {
					t.Fatal("missing initial comparison", r.OrderedCandidateIdentities)
				}
				observe("DIRECT", wait, m.quicTurn)
			}
			if e.quic.spent != visits {
				t.Fatal("wrong initial debit")
			}
			switch mode {
			case "membership denied":
				no := false
				ticket.lease.private.binding.Permissions.WithinOriginalGroup = &no
			case "retired":
				e.udpTransfer = &udpTransferLedger{Paths: []udpTransferPath{{Identity: "HK", RetiredAtUnixMS: now}}}
			case "out of budget":
				e.quic.spent = quicTrialsPerWindow
			case "no setup time":
				e.quic.through = now + 5050
			case "lost turn":
				e.quic.turn.claimedAt.Store(e.quic.latest)
			}
			keep := func(want string) {
				r, m := rank(mode)
				if m.quicTurn != nil || m.quicOrigin != e.quic.quicResponseOrigin || r.OrderedCandidateIdentities[0] != want || r.Plan.ReasonCode == routing.RoutePlanReasonShortExploration {
					t.Fatal("lost measured choice", want, r.OrderedCandidateIdentities, r.Plan.ReasonCode)
				}
			}
			switch mode {
			case "slow", "natural reply", "expired partial", "marginal":
			default:
				keep("DIRECT")
				return
			}
			now += 12000
			for range quicTrialsPerWindow - visits {
				r, m := rank(mode)
				if m.quicTurn != e.quic.turn || !m.quicTurn.claimed() || m.quicOrigin != e.quic.quicResponseOrigin ||
					r.Plan.ReasonCode != routing.RoutePlanReasonShortExploration || r.OrderedCandidateIdentities[0] != "HK" || r.OrderedCandidateIdentities[1] != "DIRECT" {
					t.Fatal("missing trial with measured failover", r.OrderedCandidateIdentities, r.Plan.ReasonCode)
				}
				keep("DIRECT") // competing request while the trial is outstanding
				if mode == "marginal" {
					observe("HK", 190, m.quicTurn)
					keep("DIRECT") // 190 beats 320 decisively, but not 220
					return
				}
				observe("HK", 30, m.quicTurn)
			}
			if e.quic.spent != quicTrialsPerWindow {
				t.Fatal("wrong debit after additional trials", e.quic.spent)
			}
			if mode == "natural reply" {
				keep("HK") // three independent replies in the first window
				return
			}
			keep("DIRECT") // two independent replies cannot promote HK

			// The first window spent 3+2. Only a natural reply reopens
			// the budget. The same peer's late HK samples are still live.
			now = e.quic.through
			if mode == "expired partial" {
				now += 12000
			}
			for range 3 {
				observe("US", 320, nil)
			}
			r, m := rank(mode)
			if mode == "expired partial" {
				if m.quicTurn != e.quic.turn || r.OrderedCandidateIdentities[0] != "DIRECT" {
					t.Fatal("retained stale partial comparison", r.OrderedCandidateIdentities)
				}
				return
			}
			if e.quic.spent != 0 || m.quicTurn != e.quic.turn || r.OrderedCandidateIdentities[0] != "HK" {
				t.Fatal("a fresh visit displaced an unfinished comparison", r.OrderedCandidateIdentities)
			}
			observe("HK", 30, m.quicTurn)
			keep("HK")
		})
	}
}

func TestMappedQUICSeparatesObservedPeersAndKeepsBudget(t *testing.T) {
	e, ticket, d := quicTestCase(t)
	a := &ticket.facts
	a.QUICAddress = "198.18.0.7"
	a.Query.Target.Identity.Kind = routing.TargetDomain
	a.Query.Target.Source = routing.TargetSourceFakeIP
	a.Query.Target.Confidence = routing.TargetConfidenceCurrentMapping
	now := d.exchange.ObservedAtUnixMS
	e.observeQUICResponse(&d, now+60000, now)
	first := e.quic
	if first == nil || first.peer != d.exchange.PeerIP || first.requested != a.QUICAddress || !first.current(ticket) {
		t.Fatal("lost native mapping")
	}
	if !first.claim(t.Context(), e, first.latest) {
		t.Fatal("no initial turn")
	}
	d.exchange.PeerIP = "8.8.4.4"
	d.exchange.StartedAtUnixMS += 350
	d.exchange.ObservedAtUnixMS += 350
	e.observeQUICResponse(&d, now+60000, now+350)
	if e.quic == first || e.quic.turn != first.turn || e.quic.claim(t.Context(), e, e.quic.latest) || e.quic.paths["US"].last[1].at != 0 {
		t.Fatal("combined remapped samples or refunded an outstanding turn")
	}
	ticket.facts.QUICAddress = "198.18.0.9"
	if e.quic.current(ticket) {
		t.Fatal("new mapping retained authority")
	}
}

func TestMappedQUICDecisionCannotSurvivePeerRoundTrip(t *testing.T) {
	e, ticket, d := quicTestCase(t)
	ticket.facts.QUICAddress = "198.18.0.7"
	q := &ticket.facts.Query.Target
	q.Identity.Kind = routing.TargetDomain
	q.Source = routing.TargetSourceFakeIP
	q.Confidence = routing.TargetConfidenceCurrentMapping
	origin := d.exchange.PeerIP
	now := d.exchange.ObservedAtUnixMS
	e.observeQUICResponse(&d, now+60000, now)
	ticket.quicOrigin = e.quic.quicResponseOrigin
	ticket.issued = now
	if !e.ownsQUICOrigin(ticket.quicOrigin) || ticket.currentPublication(nil) {
		t.Fatal("missing live comparison or authorized without a snapshot")
	}
	for i, peer := range []string{origin, "8.8.4.4", origin} {
		d.exchange.PeerIP = peer
		d.exchange.StartedAtUnixMS += 350
		d.exchange.ObservedAtUnixMS += 350
		now += 350
		e.observeQUICResponse(&d, now+60000, now)
		v := &runtimeEnhancementTargetLearningView{observedAt: now, entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{ticket.key: e}}
		if ticket.currentPublication(v) != (i == 0) {
			t.Fatalf("wrong eligibility after peer change %d", i)
		}
	}
}

func TestQUICLearningCountsOnlyNewWindows(t *testing.T) {
	var q quicLearningDeltas
	first := &quicResponseWindow{quicResponseOrigin: &quicResponseOrigin{peer: "192.0.2.1"}}
	same := *first
	rebound := &quicResponseWindow{quicResponseOrigin: &quicResponseOrigin{peer: first.peer}}
	other := &quicResponseWindow{quicResponseOrigin: &quicResponseOrigin{peer: "192.0.2.2"}}
	q.observe(nil, nil, nil)
	q.observe(nil, first, nil)
	q.observe(first, first, nil)
	q.observe(first, &same, &runtimeScopedSelectionTicket{quicOrigin: first.quicResponseOrigin, quicPaired: true})
	q.observe(&same, rebound, &runtimeScopedSelectionTicket{quicOrigin: first.quicResponseOrigin, quicPaired: true, quicTurn: &quicComparisonTurn{}})
	q.observe(rebound, other, nil)
	q.observe(other, nil, nil)
	if q != (quicLearningDeltas{samples: 4, peers: 1, bindings: 1, compared: 1, paired: 1}) {
		t.Fatal("wrong QUIC comparison counters", q)
	}
}

func TestMappedQUICSlowRotationOffersOneVisitWithoutMixingPeers(t *testing.T) {
	for _, mode := range []string{"rotating", "prompt", "only two", "overlap", "blocked peer", "already spent", "mapping changed", "real IP", "withdrawn", "expired", "other version"} {
		t.Run(mode, func(t *testing.T) {
			e, ticket, d := quicTestCase(t)
			a := &ticket.facts
			a.Query.Target.Identity.Kind = routing.TargetDomain
			if mode != "real IP" {
				a.Query.Target.Source = routing.TargetSourceFakeIP
				a.Query.Target.Confidence = routing.TargetConfidenceCurrentMapping
				a.QUICAddress = "198.18.0.7"
			}
			start := d.exchange.StartedAtUnixMS
			for i, peer := range []string{"8.8.8.8", "8.8.4.4", "8.8.8.8"} {
				if mode == "only two" && i == 0 {
					continue
				}
				if mode == "mapping changed" && i == 1 {
					a.QUICAddress = "198.18.0.8"
				}
				if mode == "other version" && i == 1 {
					a.QUICInitial = "quic_v2_initial"
					d.exchange.QUICInitialState = a.QUICInitial
				}
				d.exchange.PeerIP = peer
				if mode == "real IP" {
					a.QUICAddress = peer
				}
				elapsed := int64(630)
				if mode == "prompt" && i == 1 {
					elapsed = 260
				}
				d.exchange.StartedAtUnixMS = start + int64(i)*1000
				if mode == "overlap" && i == 1 {
					d.exchange.StartedAtUnixMS = start + 450
				}
				d.exchange.ObservedAtUnixMS = d.exchange.StartedAtUnixMS + elapsed
				d.exchange.FirstReplyElapsedMS = uint32(elapsed)
				d.exchange.AttemptID = []string{"a", "b", "c"}[i]
				e.observeQUICResponse(&d, start+45000, d.exchange.ObservedAtUnixMS)
			}
			w := e.quic
			if w == nil || w.paths["US"].last[1].at != 0 || len(w.paths) != 1 {
				t.Fatal("merged IP measurements")
			}
			now := d.exchange.ObservedAtUnixMS
			through := now + 5050
			input := routing.ScopedNativeRankInput{NowUnixMS: now}
			if mode == "already spent" {
				w.spent = 1
			}
			if mode == "expired" {
				through = start + 45000
			}
			if mode == "withdrawn" {
				off := false
				ticket.lease.private.binding.Permissions.ProxyToDirect = &off
			}
			if mode == "blocked peer" {
				input.Health = []routing.ScopedNativeRankHealth{{Identity: "DIRECT", Health: routing.PathHealth{ConsecutiveFailures: 1}}}
			}
			ids := ticket.ranked.OrderedCandidateIdentities
			id, until := w.candidate(ticket, ids, input, through)
			if _, ok := w.comparison(input, ids, through); ok {
				t.Fatal("a visit became a cross-IP comparison")
			}
			if mode == "rotating" {
				if id != "DIRECT" || until != start+45000 || !w.claim(t.Context(), e, w.latest) {
					t.Fatal("missing one approved opposing visit", id, until)
				}
				if id, _ = w.candidate(ticket, ids, input, through); id != "" {
					t.Fatal("reused a pending turn")
				}
			} else if id != "" {
				t.Fatal("unexpected alternate", id)
			}
		})
	}
}
func TestQUICLateOpeningCannotRestorePreviousPeer(t *testing.T) {
	e, ticket, d := quicTestCase(t)
	a := &ticket.facts
	a.Query.Target.Identity.Kind = routing.TargetDomain
	a.Query.Target.Source = routing.TargetSourceFakeIP
	a.Query.Target.Confidence = routing.TargetConfidenceCurrentMapping
	a.QUICAddress = "198.18.0.7"
	now := d.exchange.ObservedAtUnixMS
	e.observeQUICResponse(&d, now+60000, now)
	latest := e.quic
	d.exchange.PeerIP = "8.8.4.4"
	d.exchange.StartedAtUnixMS -= 150
	d.exchange.ObservedAtUnixMS += 200
	e.observeQUICResponse(&d, now+60000, now+200)
	if e.quic != latest {
		t.Fatal("late reply replaced new peer")
	}
}

// A fast trial can share a batch with the slower ordinary reply. Both
// evidence rows are admissible even if the ordinary one reaches the
// reducer first. Only the actual owner of the turn may settle it.
func TestQUICOutOfOrderTrialSettlesWithoutRewindingWindow(t *testing.T) {
	for _, mode := range []string{"fast", "tie", "non-owner", "stale-origin", "changed-peer", "changed-chain", "expired", "overlap", "retransmit", "idle", "wrong-version"} {
		t.Run(mode, func(t *testing.T) {
			e, ticket, d := quicTestCase(t)
			start := d.exchange.ObservedAtUnixMS
			until := start + 60_000
			for i := range 3 {
				d.exchange.ObservedAtUnixMS = start + int64(i)*400
				d.exchange.StartedAtUnixMS = d.exchange.ObservedAtUnixMS - 235
				e.observeQUICResponse(&d, until, d.exchange.ObservedAtUnixMS)
			}
			paid := e.quic
			if !paid.claim(t.Context(), e, paid.latest) {
				t.Fatal("missing trial")
			}
			// The ordinary socket is independent, but completes later in time.
			now := start + 1400
			d.exchange.ObservedAtUnixMS = now
			d.exchange.StartedAtUnixMS = now - 235
			e.observeQUICResponse(&d, until, now)
			live := e.quic
			if live.turn != paid.turn || live.latest != now {
				t.Fatal("ordinary reply lost the outstanding turn")
			}
			ticket.quicTurn, ticket.quicOrigin = paid.turn, paid.quicResponseOrigin
			ticket.ranked.OrderedCandidateIdentities = []string{"DIRECT", "US", "HK"}
			d.capture = ticket.captures["DIRECT"]
			x := &d.exchange
			x.AttemptID = "trial"
			x.CandidateIdentity = "DIRECT"
			x.FirstReplyElapsedMS = 35
			x.StartedAtUnixMS = now - 210
			x.ObservedAtUnixMS = x.StartedAtUnixMS + 35
			switch mode {
			case "tie":
				x.StartedAtUnixMS = now - 35
				x.ObservedAtUnixMS = now
			case "non-owner":
				ticket.quicTurn = nil
			case "stale-origin":
				copy := *paid.quicResponseOrigin
				ticket.quicOrigin = &copy
			case "changed-peer":
				x.PeerIP = "8.8.4.4"
				ticket.facts.QUICAddress = x.PeerIP
			case "changed-chain":
				ticket.captures["US"], _ = scopedNativeChainCapture(scopedChainCustodyForTest("US", 3))
			case "expired":
				until = now
			case "overlap":
				live.paths["DIRECT"] = quicPath{chain: d.capture.metadata, last: [shortExplorationSamples]quicRound{{now - 190, until, 40, quicProgressForTest}}}
			case "retransmit":
				x.QUICInitialAttemptCount = 2
			case "idle":
				x.ReceivedBytes = 0
			case "wrong-version":
				x.QUICInitialState = "quic_v2_initial"
				ticket.facts.QUICInitial = x.QUICInitialState
			}
			e.observeQUICResponse(&d, until, now)
			next := e.quic
			if mode != "fast" && mode != "tie" {
				if next != live {
					t.Fatal("an unrelated or inadmissible reply settled a turn")
				}
				return
			}
			if next == live || next.spent != 1 || next.turn == live.turn || next.turn.claimed() ||
				next.latest != live.latest || next.through != live.through || next.lastStart < live.lastStart ||
				next.quicResponseOrigin != live.quicResponseOrigin || live.paths["DIRECT"].last[0].at != 0 {
				t.Fatal("trial stranded the next visit, mutated the prior view or rolled back time")
			}
			if path := next.paths["DIRECT"].stats(now, now); path.count != 1 || path.low != 35 || path.until != until {
				t.Fatal("incorrect timing", path)
			}
			e.observeQUICResponse(&d, until, now)
			if e.quic != next || next.spent != 1 {
				t.Fatal("duplicate debit")
			}
			if id, _ := next.candidate(ticket, []string{"US", "HK", "DIRECT"}, routing.ScopedNativeRankInput{NowUnixMS: now}, now); id != "DIRECT" {
				t.Fatal("lost partial lead", id)
			}
		})
	}
}

// A fast Initial can precede a failed handshake. Its trial is already
// charged. Neither its raw response nor another socket can show a lead.
func TestQUICInitialResponseCannotConfirmTimingAlone(t *testing.T) {
	_, ticket, d := quicTestCase(t)
	now := d.exchange.ObservedAtUnixMS
	ids := []string{"US", "DIRECT"}
	w := quicResponseWindow{paths: map[string]quicPath{}, through: now + 60_000, turn: &quicComparisonTurn{}, spent: 1}
	in := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 60_000}
	var ready atomic.Bool
	for i, id := range ids {
		in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: id, Health: routing.PathHealth{State: routing.PathHealthHealthy, EvidenceCount: 3}})
		var p quicPath
		p.chain = ticket.captures[id].metadata
		for j := range p.last {
			p.last[j] = quicRound{at: now - int64(j)*2000, until: now + 30_000, reply: []uint32{520, 207}[i], progress: quicProgressForTest}
		}
		w.paths[id] = p
	}
	alt := w.paths["DIRECT"]
	alt.last[0].progress = func() (uint32, int64, bool) {
		if ready.Load() {
			return 1, 0, true
		}
		return 0, 0, false
	}
	w.paths["DIRECT"] = alt
	if _, ok := w.comparison(in, ids, now); ok {
		t.Fatal("two exchanges plus one Initial promoted the incomplete route")
	}
	one := alt
	one.last[1], one.last[2] = quicRound{}, quicRound{}
	w.paths["DIRECT"] = one
	if got, _ := w.candidate(ticket, ids, in, now); got != "" {
		t.Fatal("a pending sample earned another visit", got)
	}
	if w.turn.claimed() || w.spent != 1 {
		t.Fatal("a pending visit changed the budget")
	}
	ready.Store(true)
	if got, _ := w.candidate(ticket, ids, in, now); got != "DIRECT" {
		t.Fatal("follow-up did not release the next comparison", got)
	}
	w.paths["DIRECT"] = alt
	r, ok := w.comparison(in, ids, now)
	if !ok || r.ValidUntilUnixMS != now+30_000 || r.Health[1].Health.ResponseStartWaitingP50MS != 207 {
		t.Fatal("confirmation replaced original time or expiry")
	}
	for _, id := range ids {
		p := w.paths[id]
		for i := range p.last {
			partial := p
			partial.last[i].progress = nil
			w.paths[id] = partial
			if _, ok := w.comparison(in, ids, now); ok {
				t.Fatal("absent timing proof", id, i)
			}
		}
		w.paths[id] = p
	}
	if _, ok := w.comparison(in, ids, now+30_000); ok {
		t.Fatal("late progress extended an expired observation")
	}
}

// A real peer can change repeatedly behind one pinned name. Once an admitted
// trial replies on the SAME peer as the latest slow original, it can earn
// another natural measurement on that peer. The earlier peers supply only
// demand; their timings never count toward a win.
func TestMappedQUICConfirmedPairAfterRotation(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, mode := range []string{
			"confirmed", "other-peer", "unconfirmed", "original-stalled", "unpaid",
			"still-pending", "insufficient", "overlap", "wrong-origin", "expired-demand",
			"lost-grant", "slow-alternate", "bad-path", "changed-chain", "exhausted",
			"rotation-after-reply", "fresh-window", "fast-original", "regression",
		} {
			name := "proxy"
			if direct {
				name = "direct"
			}
			t.Run(name+"/"+mode, func(t *testing.T) {
				e, ticket, d := quicTestCaseWithOrigin(t, direct)
				original, other := e.candidates[0].Identity, e.candidates[len(e.candidates)-1].Identity
				a := &ticket.facts
				a.QUICAddress = "198.18.0.7"
				a.Query.Target.Identity.Kind = routing.TargetDomain
				a.Query.Target.Source = routing.TargetSourceFakeIP
				a.Query.Target.Confidence = routing.TargetConfidenceCurrentMapping
				ids := ticket.ranked.OrderedCandidateIdentities
				start := d.exchange.StartedAtUnixMS
				const peer = "8.8.4.4"
				read := func(n int64, id, ip string, delay uint32, paid bool) {
					t.Helper()
					ticket.quicOrigin, ticket.quicTurn = nil, nil
					if paid {
						if !e.quic.claim(t.Context(), e, e.quic.latest) {
							t.Fatal("turn already spent")
						}
						ticket.quicOrigin, ticket.quicTurn = e.quic.quicResponseOrigin, e.quic.turn
						if mode == "wrong-origin" {
							clone := *ticket.quicOrigin
							ticket.quicOrigin = &clone
						}
					}
					alternate := original
					if id == original {
						alternate = other
					}
					ticket.ranked.OrderedCandidateIdentities = []string{id, alternate}
					d.capture = ticket.captures[id]
					d.progress = quicProgressForTest
					if mode == "unconfirmed" && id == other || mode == "original-stalled" && n == 2 {
						d.progress = func() (uint32, int64, bool) { return 0, 0, false }
					}
					x := &d.exchange
					x.CandidateIdentity, x.PeerIP, x.FirstReplyElapsedMS = id, ip, delay
					x.StartedAtUnixMS = start + n*1000
					if mode == "overlap" && paid {
						x.StartedAtUnixMS = start + 2460
					}
					x.ObservedAtUnixMS = x.StartedAtUnixMS + int64(delay)
					x.AttemptID = string(rune('A' + n))
					until := start + 60000
					if mode == "expired-demand" && n == 0 {
						until = start + 9000
					}
					e.observeQUICResponse(&d, until, x.ObservedAtUnixMS)
				}
				if mode != "insufficient" {
					read(0, original, "8.8.8.8", 510, false)
				}
				read(1, original, peer, 530, false)
				read(2, original, peer, 522, false)
				// Three slow independent responses, only two on the current IP.
				in := routing.ScopedNativeRankInput{NowUnixMS: start + 2600, ValidUntilUnixMS: start + 60000}
				query := func() (string, int64) {
					return e.quic.candidate(ticket, ids, in, in.NowUnixMS+5050)
				}
				if id, _ := query(); (id == other) != (mode != "insufficient") {
					t.Fatal("initial trial", id)
				}
				paid := mode != "unpaid"
				ip := peer
				if mode == "other-peer" {
					ip = "8.8.8.8"
				}
				ms := uint32(195)
				if mode == "slow-alternate" {
					ms = 470
				}
				read(3, other, ip, ms, paid)
				in.NowUnixMS = start + 4000
				switch mode {
				case "still-pending":
					e.quic.turn.claimedAt.Store(e.quic.latest)
				case "unpaid":
					e.quic.spent = 1
				case "bad-path":
					in.Health = []routing.ScopedNativeRankHealth{{Identity: other, Health: routing.PathHealth{ConsecutiveFailures: 1}}}
				case "lost-grant":
					off := false
					if direct {
						ticket.lease.private.binding.Permissions.DirectToProxy = &off
					} else {
						ticket.lease.private.binding.Permissions.ProxyToDirect = &off
					}
				case "changed-chain":
					ticket.captures[original], _ = scopedNativeChainCapture(scopedChainCustodyForTest(original, 2))
				case "exhausted":
					e.quic.spent = shortExplorationSamples
				case "rotation-after-reply":
					read(4, original, "8.8.8.8", 500, false)
					in.NowUnixMS = start + 4900
				case "fresh-window":
					e.quic.through = in.NowUnixMS + 5050
				case "fast-original":
					read(4, original, peer, 125, false)
					in.NowUnixMS = start + 4900
				}
				id, until := query()
				if mode != "confirmed" && mode != "regression" {
					if id != "" {
						t.Fatal("admitted unsafe follow-up", id)
					}
					return
				}
				if id != other || until != start+60000 {
					t.Fatal("did not confirm the same peer", id, until)
				}
				delay := uint32(180)
				if mode == "regression" {
					delay = 740
				}
				read(5, other, peer, delay, true)
				in.NowUnixMS = start + 5800
				id, _ = query()
				if mode == "regression" {
					if id != "" {
						t.Fatal("slower second visit extended comparison", id)
					}
					return
				}
				if id != other {
					t.Fatal("missing third sample", id)
				}
				read(6, other, peer, 190, true)
				in.NowUnixMS = start + 6900
				if id, _ := query(); id != "" || e.quic.spent != 3 {
					t.Fatal("unbounded followup", id, e.quic.spent)
				}
				for _, key := range []string{original, other} {
					in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: key, Health: routing.PathHealth{State: routing.PathHealthHealthy, EvidenceCount: 3}})
				}
				if _, ok := e.quic.comparison(in, ids, in.NowUnixMS+5050); ok {
					t.Fatal("mixed response times from different peers")
				}
				read(7, original, peer, 520, false)
				in.NowUnixMS = start + 7900
				if _, ok := e.quic.comparison(in, ids, in.NowUnixMS+5050); !ok {
					t.Fatal("complete comparison on this peer was lost")
				}
			})
		}
	}
}

// A DNS answer may go A, B, A without changing the application mapping.
// A is usable again only after an independent visit there. Neither its old
// decision nor B's fast or slow timing is a measurement of that visit.
func TestMappedQUICRevisitKeepsOnlySamePeerMeasurements(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, mode := range []string{"paired", "third-peer", "within-window", "expired", "changed-binding", "changed-chain", "incomplete", "overlap", "pending", "returned-grant-off", "conflict", "new-window"} {
			label := "proxy"
			if direct {
				label = "direct"
			}
			t.Run(label+"/"+mode, func(t *testing.T) {
				e, a, d := quicTestCaseWithOrigin(t, direct)
				primary, other := e.candidates[0].Identity, e.candidates[len(e.candidates)-1].Identity
				ids := []string{primary, other}
				a.facts.QUICAddress = "198.18.0.7"
				m := &a.facts.Query.Target
				m.Identity.Kind = routing.TargetDomain
				m.Source = routing.TargetSourceFakeIP
				m.Confidence = routing.TargetConfidenceCurrentMapping
				const left = "192.0.2.4"
				const right = "192.0.2.9"
				start := d.exchange.StartedAtUnixMS
				sample := func(n int64, addr, id string, delay uint32, trial bool) {
					t.Helper()
					a.quicOrigin, a.quicTurn = nil, nil
					if trial {
						if !e.quic.claim(t.Context(), e, e.quic.latest) {
							t.Fatal("expected a free turn")
						}
						a.quicOrigin, a.quicTurn = e.quic.quicResponseOrigin, e.quic.turn
					}
					x := &d.exchange
					x.CandidateIdentity = id
					x.PeerIP = addr
					x.StartedAtUnixMS = start + n*1000
					if mode == "overlap" && n == 6 {
						x.StartedAtUnixMS = start + 5050
					}
					x.FirstReplyElapsedMS = delay
					x.ObservedAtUnixMS = x.StartedAtUnixMS + int64(delay)
					x.AttemptID = strconv.FormatInt(n, 10)
					d.capture = a.captures[id]
					d.progress = quicProgressForTest
					if mode == "incomplete" && n == 3 {
						d.progress = func() (uint32, int64, bool) { return 0, 0, false }
					}
					alt := other
					if id == other {
						alt = primary
					}
					a.ranked.OrderedCandidateIdentities = []string{id, alt}
					until := start + 60000
					if mode == "expired" && n == 3 {
						until = start + 5999
					}
					e.observeQUICResponse(&d, until, x.ObservedAtUnixMS)
				}
				query := func(n int64) routing.ScopedNativeRankInput {
					in := routing.ScopedNativeRankInput{NowUnixMS: start + n*1000 + 900, ValidUntilUnixMS: start + 60000}
					for _, id := range ids {
						in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: id, Health: routing.PathHealth{State: routing.PathHealthHealthy, EvidenceCount: 3}})
					}
					return in
				}
				for i := int64(0); i < 3; i++ {
					sample(i, left, primary, 520, false)
				}
				sample(3, left, other, 185, true)
				original := e.quic
				old := original.quicResponseOrigin
				sample(4, right, primary, 110, false)
				if e.quic.peer != right || len(e.quic.paths) != 1 || e.quic.spent != 1 || e.ownsQUICOrigin(old) {
					t.Fatal("retired decision, debit or IP isolation lost")
				}
				secondID, secondDelay := primary, uint32(110)
				if mode == "conflict" {
					secondID, secondDelay = other, 620
				}
				addr := right
				if mode == "third-peer" {
					addr = "192.0.2.10"
				}
				sample(5, addr, secondID, secondDelay, mode == "conflict")
				switch mode {
				case "changed-binding":
					a.facts.QUICAddress = "198.18.0.8"
				case "changed-chain":
					a.captures[other], _ = scopedNativeChainCapture(scopedChainCustodyForTest(other, 2))
				case "pending":
					e.quic.turn.claimedAt.Store(e.quic.latest)
				case "returned-grant-off":
					disabled := false
					if direct {
						a.lease.private.binding.Permissions.DirectToProxy = &disabled
					} else {
						a.lease.private.binding.Permissions.ProxyToDirect = &disabled
					}
				case "new-window":
					e.quic.through = start + 6000
				}
				before := e.quic
				sample(6, left, primary, 531, false)
				in := query(6)
				if e.ownsQUICOrigin(old) || original.paths[primary].last[0].reply != 520 || original.paths[other].last[0].reply != 185 {
					t.Fatal("restored custody or mutated old history")
				}
				if mode == "returned-grant-off" {
					if e.quic != before {
						t.Fatal("withdrawn permission updated samples")
					}
					return
				}
				if mode != "new-window" && (e.quic.spent != before.spent || e.quic.turn != before.turn) {
					t.Fatal("changed trial accounting")
				}
				var deltas quicLearningDeltas
				deltas.observe(before, e.quic, nil)
				_, seen := e.quic.paths[other]
				if mode != "paired" && mode != "within-window" && mode != "conflict" {
					if seen || deltas.resumed != 0 || e.quic.paths[primary].last[1].at != 0 {
						t.Fatal("stale or ambiguous measurements reactivated")
					}
					return
				}
				if !seen || e.quic.paths[primary].last[1].reply != 520 || e.quic.paths[primary].last[2].reply != 520 {
					t.Fatal("independent observations for the same peer were lost")
				}
				if _, ok := e.quic.comparison(in, ids, in.NowUnixMS+5050); ok {
					t.Fatal("one challenger sample was sufficient")
				}
				if mode == "within-window" {
					if id, _ := e.quic.candidate(a, ids, in, start+60000); id != "" {
						t.Fatal("expired sample funded a trial")
					}
					return
				}
				if mode == "conflict" {
					if id, _ := e.quic.candidate(a, ids, in, in.NowUnixMS+5050); id != "" {
						t.Fatal("opposite evidence on the other peer triggered another visit", id)
					}
				}
				if mode == "paired" {
					if id, _ := e.quic.candidate(a, ids, in, in.NowUnixMS+5050); id != other {
						t.Fatal("missed followup", id)
					}
				}
				sample(7, left, other, 180, true)
				sample(8, left, other, 190, true)
				in = query(8)
				scores, ok := e.quic.comparison(in, ids, in.NowUnixMS+5050)
				if mode == "conflict" {
					if ok {
						t.Fatal("an opposite lead on the intervening peer must not produce a preference")
					}
					return
				}
				if !ok || scores.Health[0].Health.ResponseStartWaitingP50MS != 520 || scores.Health[1].Health.ResponseStartWaitingP50MS != 185 {
					t.Fatal("three independent same-peer observations were not isolated", ok)
				}
				if e.quic.spent != 3 {
					t.Fatal("wrong debit count", e.quic.spent)
				}
				if deltas.peers != 1 || deltas.resumed != 1 {
					t.Fatal("missed change counter")
				}
			})
		}
	}
}

// A ranked winner can land on a previously visited peer, even though
// its admission predates learning that peer's address. Only use the old
// pair at that address. Require the current exchange to progress as well.
func TestMappedQUICWinnerReturnsToMeasuredPeer(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, mode := range []string{"ranked", "ordinary", "expired-origin", "no-pair", "no-lead", "first-packet-only", "conflict"} {
			t.Run(map[bool]string{true: "direct/", false: "proxy/"}[direct]+mode, func(t *testing.T) {
				e, a, d := quicTestCaseWithOrigin(t, direct)
				original, alt := e.candidates[0].Identity, e.candidates[len(e.candidates)-1].Identity
				ids := []string{original, alt}
				a.facts.QUICAddress = "198.18.0.7"
				target := &a.facts.Query.Target
				target.Identity.Kind, target.Source, target.Confidence = routing.TargetDomain, routing.TargetSourceFakeIP, routing.TargetConfidenceCurrentMapping
				const left, right = "192.0.2.4", "192.0.2.9"
				now := d.exchange.StartedAtUnixMS
				visit := func(ip, id string, delay uint32, how string) {
					t.Helper()
					now += 1000
					a.quicOrigin, a.quicTurn = nil, nil
					switch how {
					case "trial":
						if !e.quic.claim(t.Context(), e, e.quic.latest) {
							t.Fatal("no trial turn")
						}
						a.quicOrigin, a.quicTurn = e.quic.quicResponseOrigin, e.quic.turn
					case "ranked":
						a.quicOrigin = e.quic.quicResponseOrigin
					case "expired-origin":
						a.quicOrigin = &quicResponseOrigin{}
					}
					other := alt
					if id == alt {
						other = original
					}
					a.ranked.OrderedCandidateIdentities = []string{id, other}
					d.capture = a.captures[id]
					x := &d.exchange
					x.AttemptID, x.CandidateIdentity, x.PeerIP = strconv.FormatInt(now, 10), id, ip
					x.StartedAtUnixMS, x.ObservedAtUnixMS, x.FirstReplyElapsedMS = now, now+int64(delay), delay
					e.observeQUICResponse(&d, now+60000, x.ObservedAtUnixMS)
				}
				compare := func() (routing.ScopedNativeRankInput, bool) {
					in := routing.ScopedNativeRankInput{NowUnixMS: now + 900, ValidUntilUnixMS: now + 60000}
					for _, id := range ids {
						in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: id, Health: routing.PathHealth{State: routing.PathHealthHealthy, EvidenceCount: 3}})
					}
					return e.quic.comparison(in, ids, in.NowUnixMS+5050)
				}
				for range 3 {
					visit(left, original, 560, "")
				}
				if mode != "no-pair" {
					first := uint32(155)
					if mode == "no-lead" {
						first = 515
					}
					visit(left, alt, first, "trial")
					visit(left, alt, 165, "trial")
				}
				start := e.quic
				for range 3 {
					visit(right, original, 480, "")
				}
				for range 3 {
					visit(right, alt, 180, "trial")
				}
				if _, ok := compare(); !ok {
					t.Fatal("missing comparison at intervening peer")
				}
				prev := e.quic
				how := "ranked"
				if mode == "ordinary" || mode == "expired-origin" {
					how = mode
				}
				if mode == "first-packet-only" {
					d.progress = func() (uint32, int64, bool) { return 0, 0, false }
				}
				delay := uint32(175)
				if mode == "conflict" {
					delay = 700
				}
				visit(left, alt, delay, how)
				if e.ownsQUICOrigin(start.quicResponseOrigin) || e.ownsQUICOrigin(prev.quicResponseOrigin) || e.quic.spent != prev.spent || e.quic.turn != prev.turn || e.quic.confirmCandidate != "" {
					t.Fatal("ranked return restored old decision, changed budget or funded another trial")
				}
				scores, ok := compare()
				if mode != "ranked" {
					if ok {
						t.Fatal("unqualified peer influenced rank")
					}
					if mode != "first-packet-only" && mode != "conflict" && len(e.quic.paths) > 1 {
						t.Fatal("unqualified peer restored samples")
					}
					return
				}
				if !ok || scores.Health[0].Health.ResponseStartWaitingP50MS != 560 || scores.Health[1].Health.ResponseStartWaitingP50MS != 165 {
					t.Fatal("missing or mixed original-address measurements")
				}
			})
		}
	}
}

// Reproduce a short sequence of successful HTTP/3 requests. Each address
// has a comparison of its own. Neither has three replies on both paths.
func TestMappedQUICBalancedPairsOnReturningPeer(t *testing.T) {
	for _, direct := range []bool{false, true} {
		name := "proxy"
		if direct {
			name = "direct"
		}
		for _, mode := range []string{
			"pair", "reordered", "return again", "one-sided", "short", "same-address",
			"conflict", "near", "late", "incomplete", "expired", "through", "different-chain",
			"no-health", "not-admitted", "missing-reply", "new-window", "third-branch", "real-ip", "overlap",
		} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				e, a, d := quicTestCaseWithOrigin(t, direct)
				origin, other := e.candidates[0].Identity, e.candidates[len(e.candidates)-1].Identity
				ids := []string{origin, other}
				a.facts.QUICAddress = "198.18.0.7"
				target := &a.facts.Query.Target
				target.Identity.Kind, target.Source, target.Confidence = routing.TargetDomain, routing.TargetSourceFakeIP, routing.TargetConfidenceCurrentMapping
				const left, right = "192.0.2.4", "192.0.2.9"
				start := d.exchange.StartedAtUnixMS
				visit := func(n int64, id, ip string, ms uint32) {
					t.Helper()
					a.quicOrigin, a.quicTurn = nil, nil
					alt := other
					if id != origin {
						alt = origin
						if !e.quic.claim(t.Context(), e, e.quic.latest) {
							t.Fatal("missing independent turn")
						}
						a.quicTurn, a.quicOrigin = e.quic.turn, e.quic.quicResponseOrigin
					}
					a.ranked.OrderedCandidateIdentities = []string{id, alt}
					d.capture = a.captures[id]
					d.progress = quicProgressForTest
					if mode == "incomplete" && n == 4 {
						d.progress = func() (uint32, int64, bool) { return 0, 0, false }
					}
					at := start + n*1000
					if mode == "overlap" && n == 6 {
						at = start + 5050
					}
					x := &d.exchange
					x.PeerIP, x.CandidateIdentity, x.FirstReplyElapsedMS = ip, id, ms
					x.AttemptID = strconv.FormatInt(n, 10)
					x.StartedAtUnixMS, x.ObservedAtUnixMS = at, at+int64(ms)
					until := start + 60000
					if n == 4 {
						until = start + 24000
					}
					e.observeQUICResponse(&d, until, x.ObservedAtUnixMS)
				}
				for j := int64(0); j < 3; j++ {
					visit(j, origin, left, 510+uint32(j))
				}
				visit(3, other, left, 178)
				first := e.quic
				switch mode {
				case "one-sided":
					visit(4, origin, right, 540)
				case "conflict":
					visit(4, other, right, 950)
				case "near":
					visit(4, other, right, 350)
				default:
					visit(4, other, right, 190)
				}
				if mode != "missing-reply" {
					visit(5, origin, right, 530)
				}
				visit(6, origin, left, 520)
				if mode != "short" {
					delay := uint32(183)
					if mode == "late" {
						delay = 455
					}
					visit(7, other, left, delay)
				}
				if mode == "return again" {
					visit(8, origin, right, 530)
				}
				w := e.quic
				in := routing.ScopedNativeRankInput{NowUnixMS: start + 9000, ValidUntilUnixMS: start + 60000}
				for _, id := range ids {
					in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: id, Health: routing.PathHealth{State: routing.PathHealthHealthy, EvidenceCount: 3}})
				}
				through := start + 14050
				switch mode {
				case "reordered":
					slices.Reverse(in.Health)
				case "same-address":
					w.previous.peer = w.peer
				case "expired":
					in.NowUnixMS = start + 24000
					through = in.NowUnixMS + 5050
				case "through":
					through = start + 24000
				case "different-chain":
					o := w.previous.paths[other]
					o.chain = RuntimeEnhancementTargetNativeChainMetadata{}
					w.previous.paths[other] = o
				case "no-health":
					in.Health[1].Health.EvidenceCount = 2
				case "not-admitted":
					ids = ids[:1]
				case "new-window":
					w.through = through
				case "third-branch":
					w.previous.paths["other"] = quicPath{}
				case "real-ip":
					w.mapped = false
				}
				scores, ok := w.pairedComparison(in, ids, through)
				if ok != (mode == "pair" || mode == "reordered" || mode == "return again") {
					t.Fatalf("balanced ranking admitted=%t", ok)
				}
				if in.Health[0].Health.ResponseStartSampleCount != 0 || in.Health[1].Health.ResponseStartSampleCount != 0 || first.paths[other].last[1].at != 0 {
					t.Fatal("changed input health or historical receipts")
				}
				if !ok {
					return
				}
				if mode == "reordered" {
					slices.Reverse(scores.Health)
				}
				base, chosen := scores.Health[0].Health, scores.Health[1].Health
				if scores.ValidUntilUnixMS != start+24000 || base.ResponseStartSampleCount != 3 || chosen.ResponseStartSampleCount != 3 ||
					base.ResponseStartWaitingP50MS != 520 || chosen.ResponseStartWaitingP50MS != 183 || w.spent != 3 || w.turn.claimed() {
					t.Fatal("expected equal per-address weights, unextended deadline and untouched trial budget", base, chosen, w.spent)
				}
			})
		}
	}
}
