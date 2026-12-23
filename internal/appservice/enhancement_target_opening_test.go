package appservice

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestOpeningBatchIndependentClaims(t *testing.T) {
	var b tcpOpeningBatch
	ids := []string{"A", "B", "C", "D", "E", "F", "G"}
	branches := []routing.ScopedNativeRankCandidate{{Identity: "DIRECT", Direction: "direct"}}
	for _, id := range ids {
		branches = append(branches, routing.ScopedNativeRankCandidate{Identity: id, Direction: "proxy"})
	}
	if b.nextBackup(branches, ids, "unknown") != "" || b.nextBackup(branches, ids, "C") != "C" {
		t.Fatal("changed first choice")
	}
	if got := b.nextBackup(branches, []string{"C", "B", "A"}, "C"); got != "B" {
		t.Fatalf("reordered queue reassigned a spent slot to %q", got)
	}
	if b.nextBackup(branches, []string{"B", "C"}, "B") != "" || b.nextBackup(branches, []string{"A", "A"}, "A") != "" {
		t.Fatal("duplicate or exhausted queue got another opening")
	}
	got := make(chan string, 128)
	var work sync.WaitGroup
	for range cap(got) {
		work.Go(func() { got <- b.nextBackup(branches, ids, "C") })
	}
	work.Wait()
	close(got)
	used := map[string]bool{"C": true, "B": true}
	for id := range got {
		if id == "" {
			continue
		}
		if used[id] {
			t.Fatal("duplicate backup", id)
		}
		used[id] = true
	}
	if len(used) != len(ids) {
		t.Fatal("missed eligible challenger", used)
	}
}

func TestOpeningBatchScopedTCP(t *testing.T) {
	for _, scenario := range []string{"direct", "pending", "followers", "released", "too soon", "short burst", "burst peer", "retired peer", "preparing peer", "reused peer", "burst floor", "burst concurrent", "unsupported", "stale", "changed chain", "other target", "concurrent", "other network", "paused", "missing permission"} {
		t.Run(scenario, func(t *testing.T) {
			p, _, flow, x := shortExplorationFixture(t)
			if scenario == "direct" {
				p, _, flow, x = directShortFixture(t)
				c := x.Query.Candidates[1]
				c.Identity = flow.lease.private.binding.Roots[1].RuntimeIdentity + "/rn1:" + strings.Repeat("c", 32)
				x.Query.Candidates = append(x.Query.Candidates, c)
			}
			q := x.Query
			for i := range q.Candidates {
				q.Candidates[i].SemanticSHA256 = speedPriorHash(i)
			}
			b := &flow.lease.private.binding
			yes := true
			b.Permissions.Hedge = &yes
			p.collection.private.planning.Behavior.MaxParallelAttempts = 2
			p.collection.private.planning.Behavior.FallbackPermissions.AllowHedge = true
			ranker, err := p.candidateRanker(q.Candidates, true)
			if err != nil {
				t.Fatal(err)
			}
			match, _ := routing.RoutePlanTargetMatchKey(q.Target.Identity)
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}})
			store := p.selectionStore()
			now := x.ObservedAtUnixMS
			key := runtimeEnhancementLearningKey{Target: q.Target.Identity}
			open := func(at int64, index int) (*RuntimeEnhancementTargetSelectionTicket, routing.ScopedNativeRankResult) {
				t.Helper()
				captures := make(map[string]runtimeScopedNativeChainCapture)
				for _, c := range q.Candidates {
					g := uint64(1)
					if scenario == "changed chain" && index > 0 {
						g++
					}
					captures[c.Identity], _ = scopedNativeChainCapture(&backupRaceCustody{scopedChainCustodyForTest(c.Identity, g), true})
				}
				q2 := q
				k := key
				if scenario == "other target" && index > 0 {
					q2.Target.Identity.Port++
					k.Target = q2.Target.Identity
				}
				if scenario == "other network" && index > 0 {
					k.DNSContextID = "other"
				}
				st := &runtimeScopedSelectionTicket{slot: index, learner: p, store: store, key: k, lease: flow.lease, issued: at, until: at + 15000,
					healthReadStage: "entry_missing", captures: captures, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q2}}
				w := &RuntimeEnhancementTargetSelectionTicket{private: st}
				st.preparing.Store(true)
				store.tickets[index].Store(w)
				in := routing.ScopedNativeRankInput{NowUnixMS: at, ValidUntilUnixMS: at + 15000, MatchKey: match, Network: p.network,
					ColdOriginalIdentity: q.OriginalCandidateIdentity, ProfileFallbackProtocol: routing.TargetTCP}
				if scenario == "paused" && index > 0 {
					in.ProfileFallbackProtocol = ""
				}
				r, _, err := st.rankWithMeasurements(context.Background(), ranker, in, RuntimeEnhancementTargetHealth{}, selectionEvidence{through: at + 5000, unseen: true})
				if err != nil {
					t.Errorf("rank: %v", err)
				}
				st.ranked = r
				st.preparing.Store(false)
				return w, r
			}
			first, r := open(now, 0)
			if first.private.opening == nil || r.Plan.Secondary == nil || r.OrderedCandidateIdentities[0] != q.OriginalCandidateIdentity || r.Plan.HedgeDelayMS != 10 {
				t.Fatalf("no batch %+v", r.Plan)
			}
			if scenario == "direct" {
				_, next := open(now, 1)
				if next.Plan.Primary != r.Plan.Primary || next.Plan.Secondary == nil || *next.Plan.Secondary == *r.Plan.Secondary || next.Plan.HedgeDelayMS != r.Plan.HedgeDelayMS {
					t.Fatal("concurrent races duplicated a backup", r, next)
				}
				_, last := open(now, 2)
				if *last.Plan.Secondary != *r.Plan.Secondary || last.Plan.HedgeDelayMS < 50 {
					t.Fatal("ordinary plan did not resume")
				}
				return
			}
			first.private.raceCandidates.Store(2)
			if scenario == "followers" {
				all := make([]*RuntimeEnhancementTargetSelectionTicket, 8)
				for i := range all {
					child, rank := open(now+1, i+1)
					child.private.raceCandidates.Store(2)
					if rank.Plan.HedgeDelayMS != 50 || child.OpeningTLSOpportunity() == nil {
						t.Fatal("follower did not preserve its original stagger", rank.Plan)
					}
					all[i] = child
				}
				drain := func() int {
					n := 0
					for _, child := range all {
						select {
						case <-child.OpeningTLSOpportunity():
							n++
						default:
						}
					}
					return n
				}
				first.NoteOpeningChallenger(q.OriginalCandidateIdentity)
				if drain() != 0 {
					t.Fatal("the primary cannot issue a challenger signal")
				}
				first.NoteOpeningChallenger(r.OrderedCandidateIdentities[1])
				if drain() != 2 {
					t.Fatal("early comparison budget did not cover exactly two waiters")
				}
				first.NoteOpeningChallenger(r.OrderedCandidateIdentities[1])
				if drain() != 0 {
					t.Fatal("duplicate receipt purchased another signal")
				}
				return
			}
			if scenario != "unsupported" {
				first.NoteNonTLSOpening()
			}
			at := now + 200
			switch scenario {
			case "burst peer", "burst concurrent", "burst floor", "retired peer", "preparing peer", "reused peer":
				at = now + routing.OpeningHedgeDelayMS
				child, plan := open(now+2, 67)
				if child.private.openingPeer == nil || plan.Plan.Primary != r.Plan.Primary {
					t.Fatal("second independent request must preserve the original")
				}
				switch scenario {
				case "retired peer":
					child.CompleteSelection()
				case "reused peer":
					child.CompleteSelection()
					store.tickets[67].Store(&RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{slot: 67, store: store}})
				case "preparing peer":
					child.private.preparing.Store(true)
				case "burst floor":
					at--
				}
			case "too soon":
				at = now + 49
			case "short burst":
				at = now + 50
			case "stale":
				at = now + observationFreshnessMS
			case "released":
				first.CompleteSelection()
			case "missing permission":
				no := false
				b.Permissions.ProxyToDirect = &no
			}
			var trials atomic.Int32
			test := func(i int) {
				ticket, plan := open(at, i)
				if ticket.private.openingTrial {
					trials.Add(1)
					if plan.Plan.Secondary != nil || plan.OrderedCandidateIdentities[0] != "DIRECT" || plan.Plan.ReasonCode != routing.RoutePlanReasonShortExploration {
						t.Error("bad scoped trial", plan)
					}
				} else if plan.Plan.Primary != r.Plan.Primary {
					t.Error("lost original", plan)
				}
			}
			if scenario == "concurrent" || scenario == "burst concurrent" {
				var wg sync.WaitGroup
				for i := range 64 {
					wg.Go(func() { test(i + 1) })
				}
				wg.Wait()
			} else {
				test(1)
			}
			want := int32(0)
			if scenario == "pending" || scenario == "short burst" || scenario == "concurrent" || scenario == "burst concurrent" || scenario == "burst peer" {
				want = 1
			}
			if trials.Load() != want || p.pendingOpeningTrial(key, at) != (want > 0) {
				t.Fatal("trial count", trials.Load(), want)
			}
		})
	}
}

// This is just the identity predicate, not a fabricated Current witness.
// The socket lab exercises the full authenticated renewal and revoke paths.
func TestOpeningRenewalMustKeepObservationScope(t *testing.T) {
	scope := runtimeEnhancementLearningScopeKey{ProfileID: "profile", RecordID: "match", CollectionEpoch: 3, SlotEpoch: 5}
	key := runtimeEnhancementLearningKey{Scope: scope, DNSContextID: "old", RuleFingerprint: "match"}
	store := new(stateStore)
	cache := new(runtimeEnhancementTargetLearningStore)
	ticket := func() *runtimeScopedSelectionTicket {
		lease := &RuntimeEnhancementExecutionLease{private: &runtimeEnhancementExecutionLease{store: store, clockIncarnation: 1}}
		learner := &runtimeEnhancementTargetLearner{cache: cache, policySHA256: "policy", keys: map[*RuntimeEnhancementExecutionLease]runtimeEnhancementLearningScopeKey{lease: scope}}
		return &runtimeScopedSelectionTicket{lease: lease, learner: learner, key: key}
	}
	for _, condition := range []string{"same", "slot", "record", "collection", "policy", "store", "clock", "scope", "DNS", "cache", "socket", "binding"} {
		t.Run(condition, func(t *testing.T) {
			old, next := ticket(), ticket()
			stream := &runtimeScopedTransferFlow{key: key, lease: old.lease}
			prior := &runtimeScopedSelectionPrior{ticket: old, flow: &RuntimeEnhancementTargetFlow{private: stream}}
			changed := scope
			switch condition {
			case "slot":
				changed.SlotEpoch++
			case "record":
				changed.RecordID = "other"
			case "collection":
				changed.CollectionEpoch++
			case "policy":
				next.learner.policySHA256 = "other"
			case "store":
				next.lease.private.store = new(stateStore)
			case "clock":
				next.lease.private.clockIncarnation++
			case "scope":
				old.learner.keys = nil
			case "DNS":
				next.key.DNSContextID = "new"
			case "cache":
				next.learner.cache = new(runtimeEnhancementTargetLearningStore)
			case "socket":
				stream.key.BindingOrdinal++
			case "binding":
				stream.lease = next.lease
			}
			next.learner.keys[next.lease] = changed
			if got := next.sameOpeningGrant(prior); got != (condition == "same") {
				t.Fatalf("same scope = %t", got)
			}
		})
	}
}

func TestOpeningBatchHashNeighborsDoNotEvictEachOther(t *testing.T) {
	var s runtimeScopedSelectionStore
	const now int64 = 100000
	stride := uint64(len(s.openings))
	last := stride - 1
	var live [4]*tcpOpeningBatch
	for i := range live {
		hash := last + uint64(i)*stride
		slot, prior := s.openingSlot(hash, now)
		live[i] = &tcpOpeningBatch{hash: hash, start: now, spent: i == 3}
		if slot == nil || prior != nil || !slot.CompareAndSwap(nil, live[i]) {
			t.Fatal("unused slot skipped", i)
		}
	}
	if slot, _ := s.openingSlot(last+4*stride, now); slot != nil {
		t.Fatal("full neighborhood evicted a live opening")
	}
	for i, b := range live {
		if slot, found := s.openingSlot(b.hash, now+1); slot == nil || found != b || found.reusable(now+1) {
			t.Fatal("unrelated target won a claim", i)
		}
	}
	// The earlier slot is now reusable. The existing paid one is still
	// reachable and cannot open a second budget.
	if _, b := s.openingSlot(live[3].hash, now+observationFreshnessMS); b != live[3] || b.reusable(now+observationFreshnessMS) {
		t.Fatal("spent slot shadowed by an older neighbor")
	}
	if _, b := s.openingSlot(last+4*stride, now+observationFreshnessMS); b != live[0] || !b.reusable(now+observationFreshnessMS) {
		t.Fatal("expired slot did not recycle")
	}
}

type openingFetchWitness struct {
	selectionTestAdoption
	wait time.Duration
}

func (w *openingFetchWitness) PendingOpeningWait(fetchOnly bool) time.Duration {
	if !fetchOnly {
		return 4 * time.Second
	}
	return w.wait
}

// Two waits are useful only when they are independent, authorized and
// refer to the same chain. A single completed wait cannot move a request.
func TestOpeningBatchLiveFetchAfterQuiet(t *testing.T) {
	for _, mode := range []string{"live", "before-worker", "too-soon", "opaque", "wrong-receipt", "other-path",
		"empty-record", "another-visit", "old-dial", "extra-receipt", "active-probe", "event-path", "after-close",
		"old-unknown", "other-dial", "other-close", "prior-reply", "new-reply", "history-replaced", "same-attempt", "expired", "expired-prior", "different-grant", "retired", "reply-first", "short-budget"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x, c := quietFixture(t, false)
			at := x.ObservedAtUnixMS
			const last = "first"
			e = quietFetchVisit(p, e, f, x, c, last, at-3000, at, at+120_000, 2400*time.Millisecond, true)
			if e.quiet == nil {
				t.Fatal("missing first wait")
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			old := &runtimeScopedSelectionPrior{ticket: &runtimeScopedSelectionTicket{issued: at - 3100, lease: f.lease}, actual: x.CandidateIdentity, attempt: last, until: at + 90_000}
			opened := &runtimeScopedSelectionTicket{slot: 2, key: key, issued: at + 3100, until: at + 100_000, learner: p, lease: f.lease}
			opened.opening = &tcpOpeningBatch{first: opened.slot, start: opened.issued}
			opened.opening.plain.Store(true)
			path := routing.BoundPathRef{Name: x.CandidateIdentity}
			w := &openingFetchWitness{wait: 2 * time.Second}
			w.flow = &RuntimeEnhancementTargetFlow{private: f}
			w.ticket = &RuntimeEnhancementTargetSelectionTicket{private: opened}
			prior := &runtimeScopedSelectionPrior{ticket: opened, attempt: "waiting", adoption: w, flow: w.flow, actual: x.CandidateIdentity, capture: c, until: old.until, plan: routing.RoutePlan{Primary: path}}
			req := &runtimeScopedSelectionTicket{learner: p, key: key, issued: at + 5600}
			through := at + 12000
			dial := routing.TargetEvidenceKey{Target: key.Target, Path: path, Level: routing.TargetEvidenceDial}
			recv := routing.TargetEvidenceKey{Target: key.Target, Path: path, Level: routing.TargetEvidenceBidirectional}
			e.adoptions = []RuntimeEnhancementTargetTransferAdoption{
				{AttemptID: last, Stage: "transport_closed", CandidateIdentity: x.CandidateIdentity, AdapterChain: c.metadata.AdapterChain, UploadBytes: 392, ObservedAtUnixMS: at},
				{AttemptID: prior.attempt, Stage: "adapter_return", CandidateIdentity: prior.actual, AdapterChain: c.metadata.AdapterChain},
			}
			e.snapshot.Records = []routing.TargetEvidenceRecord{
				{Key: dial, Events: []routing.TargetObservation{{RequestID: last, AttemptID: last, Outcome: routing.TargetEvidenceUnknown}, {RequestID: prior.attempt, AttemptID: prior.attempt, Outcome: routing.TargetEvidenceUnknown}}},
				{Key: recv, Events: []routing.TargetObservation{{RequestID: last, AttemptID: last + ":1", Outcome: routing.TargetEvidenceUnknown, ObservedAtUnixMS: at}}},
			}
			for _, r := range e.snapshot.Records {
				for i := range r.Events {
					r.Events[i].Key, r.Events[i].Source = r.Key, routing.TargetEvidencePassive
				}
			}
			publish := func() {
				p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
			}
			publish()
			if !opened.nextFetchOpening(old, p.cache.view.Load()) {
				t.Fatal("inactive opening")
			}
			if mode == "different-grant" {
				opened.lease = &RuntimeEnhancementExecutionLease{}
				if opened.nextFetchOpening(old, p.cache.view.Load()) {
					t.Fatal("different grant accepted")
				}
				return
			}
			switch mode {
			case "another-visit":
				opened.issued = at + liveFetchWindowMS
				opened.opening.start = opened.issued
				if opened.nextFetchOpening(old, p.cache.view.Load()) {
					t.Fatal("joined two unrelated visits")
				}
			case "extra-receipt":
				e.adoptions = append(e.adoptions, e.adoptions[1])
			case "empty-record":
				e.snapshot.Records[1].Events = nil
			case "old-dial":
				e.snapshot.Records[0].Events[0].AttemptID = "other"
			case "active-probe":
				e.snapshot.Records[1].Events[0].Source = routing.TargetEvidenceActiveProbe
			case "event-path":
				e.snapshot.Records[0].Events[1].Key.Path = routing.BoundPathRef{Name: "unrelated"}
			case "after-close":
				e.snapshot.Records[1].Events[0].ObservedAtUnixMS++
			case "before-worker":
				e.adoptions = e.adoptions[:1]
				e.snapshot.Records[0].Events = e.snapshot.Records[0].Events[:1]
			case "too-soon":
				w.wait--
			case "opaque":
				w.wait = 0
			case "wrong-receipt":
				e.adoptions[1].AttemptID = "third"
			case "other-path":
				e.snapshot.Records[1].Key.Path = routing.BoundPathRef{Name: "HK"}
			case "old-unknown":
				e.snapshot.Records[1].Events[0].RequestID = "other"
			case "other-dial":
				e.snapshot.Records[0].Events[1].AttemptID = "unrelated"
			case "other-close":
				e.adoptions[0].ObservedAtUnixMS++
			case "prior-reply":
				e.snapshot.Records[1].Events[0].Outcome = routing.TargetEvidenceSuccess
			case "new-reply":
				e.adoptions[1].DownloadBytes = 1
			case "history-replaced":
				h := *e.quiet
				h.attempt = "replacement"
				e.quiet = &h
			case "same-attempt":
				prior.attempt = last
			case "expired":
				e.quiet.until = through
			case "expired-prior":
				prior.until = through
			case "retired":
				prior.retired.Store(true)
			case "reply-first":
				e = e.endQuietRun(prior.actual, at+2000)
			case "short-budget":
				e.shortBudget = &runtimeShortExplorationBudget{}
			}
			publish()
			h, ok := req.openingUnanswered(prior, through)
			want := mode == "live" || mode == "before-worker"
			if ok != want || ok && h != e.quiet {
				t.Fatalf("valid live wait=%v, want %v", ok, want)
			}
			if ok {
				w.wait = 0
				if req.sameOpeningWait(prior, through, h) {
					t.Fatal("lost live read before reservation")
				}
			}
		})
	}
}

func TestOpeningBatchPlanAndReadDeadlines(t *testing.T) {
	// A still-current holder must never pass its previous plan on to Rank
	// after that plan expires. Check the opposite ordering as well.
	for _, until := range []int64{10_000, 30_000} {
		p := &runtimeScopedSelectionPrior{until: until, plan: routing.RoutePlan{ValidUntilUnixMS: 20_000}}
		cut := min(until, p.plan.ValidUntilUnixMS)
		if !p.retainsPlan(cut-1) || p.retainsPlan(cut) || p.retainsPlan(cut+1) {
			t.Fatal("plan retained beyond first deadline", until)
		}
	}
}

// All admission and credential checks precede this reduction. A single
// genuine pending read can survive reporting of the other dial attempts.
// A reply, stale admission, different route or orphan cannot be ignored.
func TestOpeningDialSet(t *testing.T) {
	for _, direction := range []string{"DIRECT", "Review"} {
		for _, scenario := range []string{"connected", "one", "reordered", "other", "unexpected", "early", "expired", "orphan", "unpaired", "duplicate", "connect", "wrongkey", "response", "error", "trial", "chain", "later", "nonpassive", "oldwave", "progress", "fallback", "extra"} {
			t.Run(direction+"/"+scenario, func(t *testing.T) {
				target := routing.TargetIdentity{Value: "cold.example", Protocol: routing.TargetTCP}
				prior := &runtimeScopedSelectionPrior{actual: direction, attempt: "one", ticket: &runtimeScopedSelectionTicket{issued: 1000}}
				prior.plan.Primary.Name = direction
				prior.capture.metadata.AdapterChain = []string{direction}
				req := &runtimeScopedSelectionTicket{issued: 1300}
				req.key.Target = target
				req.facts.Query.OriginalAdapter = direction
				key := routing.TargetEvidenceKey{Level: routing.TargetEvidenceDial, Target: target, Path: prior.plan.Primary}
				record := routing.TargetEvidenceRecord{Key: key}
				e := runtimeEnhancementTargetLearningEntry{}
				for _, id := range []string{"one", "two"} {
					a := RuntimeEnhancementTargetTransferAdoption{ObservedAtUnixMS: 1010, Stage: "adapter_return", AttemptID: id, CandidateIdentity: direction, AdapterChain: []string{direction},
						Selection: RuntimeEnhancementTargetSelectionFacts{SelectedCandidateIdentity: direction, ActualAttemptLane: "rank_selected", RankBasis: string(routing.RoutePlanReasonOriginalPreferred)}}
					e.adoptions = append(e.adoptions, a)
					r := routing.TargetObservation{AttemptID: id, RequestID: id, Key: key, Source: routing.TargetEvidencePassive, StartedAtUnixMS: 1001, ObservedAtUnixMS: 1010, ValidUntilUnixMS: 9000, Outcome: routing.TargetEvidenceUnknown}
					record.Events = append(record.Events, r)
					if scenario == "one" {
						break
					}
				}
				if direction == "DIRECT" || scenario == "connect" {
					v := record.Events[0]
					v.RequestID += ":target_tcp_connected"
					v.Outcome = routing.TargetEvidenceSuccess
					record.Events = append(record.Events, v)
				}
				want := false
				switch scenario {
				case "one", "connected":
					want = true
				case "reordered":
					record.Events[0], record.Events[1] = record.Events[1], record.Events[0]
					want = true
				case "other":
					e.adoptions[0].CandidateIdentity = "other"
				case "unexpected":
					prior.attempt = "elsewhere"
				case "early":
					record.Events[0].StartedAtUnixMS = 999
				case "expired":
					record.Events[0].ValidUntilUnixMS = req.issued
				case "orphan":
					record.Events[0].AttemptID = "other"
				case "unpaired":
					record.Events = record.Events[1:]
				case "duplicate":
					record.Events[0] = record.Events[1]
				case "connect":
					want = direction == "DIRECT"
				case "wrongkey":
					record.Key.Path.Name = "new"
				case "response":
					e.adoptions[1].DownloadBytes = 1024
				case "error":
					record.Events[1].Outcome = routing.TargetEvidenceFailure
				case "trial":
					e.adoptions[1].Selection.TrialIdentitySHA256 = "trial"
				case "chain":
					e.adoptions[1].AdapterChain[0] = "other"
				case "later":
					record.Events[1].ObservedAtUnixMS = 1310
				case "nonpassive":
					record.Events[1].Source = routing.TargetEvidenceActiveProbe
				case "oldwave":
					req.issued = prior.ticket.issued + observationFreshnessMS
				case "progress":
					e.adoptions[1].Stage = "transport_opened"
				case "fallback":
					e.adoptions[1].Selection.ActualAttemptLane = "ordered_prebusiness_fallback"
				case "extra":
					record.Events = append(record.Events, record.Events[0])
				}
				e.snapshot.Records = []routing.TargetEvidenceRecord{record}
				if req.openingDials(prior, &e) != want {
					t.Fatalf("expected %t", want)
				}
			})
		}
	}
}
