package appservice

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestTrialWindowAdmissionAndRefund(t *testing.T) {
	for _, width := range []int{1, 2} {
		var p trialPacer
		var won atomic.Int64
		var group sync.WaitGroup
		for i := 1; i <= 128; i++ {
			group.Go(func() {
				ticket, ok := p.reserve(42, uint64(i), 100, 0, trialUnknown, width)
				if ok {
					ticket.settle(true)
					won.Add(1)
				}
			})
		}
		group.Wait()
		if int(won.Load()) != width {
			t.Fatal("wrong number of independent winners", won.Load())
		}
	}
	var p trialPacer
	held, ok := p.reserve(42, 1, 100, 0, trialUnknown, 1)
	if !ok {
		t.Fatal("first ticket rejected")
	}
	if _, ok = p.reserve(42, 1, 100, 0, trialUnknown, 1); ok {
		t.Fatal("unsettled ticket reused")
	}
	held.settle(false)
	other, ok := p.reserve(42, 2, 101, 0, trialUnknown, 1)
	if !ok {
		t.Fatal("lost rank kept claim")
	}
	other.settle(true)
	held.settle(false)
	if _, ok = p.reserve(42, 3, 102, 0, trialUnknown, 1); ok {
		t.Fatal("stale refund removed peer")
	}
	if _, ok = p.reserve(42, 2, 102, 0, trialUnknown, 1); !ok {
		t.Fatal("single-target budget reduced")
	}
	if _, ok = p.reserve(42+uint64(len(p)), 5, 103, 0, trialUnknown, 1); !ok {
		t.Fatal("collision shared another scope's debt")
	}
	if _, ok = p.reserve(42, 6, 103, 0, trialIndependent, 1); !ok {
		t.Fatal("independent evidence had to wait")
	}
}

func TestTrialWindowPriorityBoundedAndNotRenewable(t *testing.T) {
	var p trialPacer
	request := func(id uint64, at, debt int64, want bool) {
		t.Helper()
		ticket, ok := p.reserve(1, id, at, debt, trialUnknown, 1)
		if ok != want {
			t.Fatalf("target %d tick %d: %v", id, at, ok)
		}
		ticket.settle(ok)
	}
	request(1, 1, 0, true)
	request(2, 10, 8, false)
	request(3, 20, 4, false)
	request(2, trialSpanMS, 8, false)
	request(2, trialSpanMS+1, 8, false)
	request(3, trialSpanMS+1, 4, true)
	request(2, trialSpanMS+2, 8, false)
	request(1, 2*trialSpanMS+1, 0, false)
	request(1, 2*trialSpanMS+trialSpanMS/4+1, 0, true)
	request(2, 2*trialSpanMS+trialSpanMS/4+2, 8, false)
	request(2, 3*trialSpanMS+1, 8, true)
}

func TestTrialPaceUsesIndependentWholeDeliveries(t *testing.T) {
	own := trialRange{1, 230, 231}
	peers := trialRange{5, 228, 237}
	for _, tc := range []struct {
		name                             string
		observed, neighbors, alternative trialRange
		want                             trialCadence
	}{
		{"ongoing", trialRange{}, peers, trialRange{3, 12, 20}, trialUnknown},
		{"common burst", own, peers, trialRange{}, trialUnknown},
		{"slower", own, peers, trialRange{1, 610, 634}, trialCostly},
		{"fast start slow delivery", own, peers, trialRange{6, 20, 300}, trialUnknown},
		{"inconsistent", own, peers, trialRange{3, 20, 220}, trialUnknown},
		{"distinct prompt", own, peers, trialRange{1, 24, 26}, trialIndependent},
		{"no extrapolation", trialRange{1, 36, 39}, peers, trialRange{3, 12, 28}, trialUnknown},
		{"significant headroom", trialRange{1, 800, 999}, peers, trialRange{}, trialIndependent},
		{"two sites", own, trialRange{1, 400, 420}, trialRange{}, trialPromising},
	} {
		if got := (trialDemand{completed: tc.observed}).pace(tc.neighbors, tc.alternative); got != tc.want {
			t.Errorf("%s: %d want %d", tc.name, got, tc.want)
		}
	}
}

func TestTrialScopeIncludesEveryBoundaryExceptTargetName(t *testing.T) {
	k := runtimeEnhancementLearningKey{}
	k.Target.Value = "one.example"
	k.Target.Port = 443
	k.Target.Protocol = routing.TargetTCP
	q := RuntimeEnhancementTargetQuery{OriginalCandidateIdentity: "first"}
	known := trialScopeFor(k, q)
	k.Target.Value = "two.example"
	if trialScopeFor(k, q) != known {
		t.Fatal("did not coordinate independent targets")
	}
	for _, change := range []func(*runtimeEnhancementLearningKey){
		func(k *runtimeEnhancementLearningKey) { k.Scope.ProfileID = "other" },
		func(k *runtimeEnhancementLearningKey) { k.Scope.RecordID = "permission" },
		func(k *runtimeEnhancementLearningKey) { k.Scope.CollectionEpoch++ },
		func(k *runtimeEnhancementLearningKey) { k.Scope.Network.Generation++ },
		func(k *runtimeEnhancementLearningKey) { k.Scope.Network.DNSEpoch++ },
		func(k *runtimeEnhancementLearningKey) { k.BindingOrdinal++ },
		func(k *runtimeEnhancementLearningKey) { k.Target.Protocol = routing.TargetUDP },
		func(k *runtimeEnhancementLearningKey) { k.Target.Port = 80 },
		func(k *runtimeEnhancementLearningKey) { k.Target.Family = "other" },
		func(k *runtimeEnhancementLearningKey) { k.CandidateWindow++ },
	} {
		next := k
		change(&next)
		if trialScopeFor(next, q) == known {
			t.Fatalf("crossed scope boundary")
		}
	}
	q.OriginalCandidateIdentity = "second"
	if trialScopeFor(k, q) == known {
		t.Fatal("manual default crossed")
	}
}

func TestTrialBaselineImmutableDistinctBoundedAndRetractable(t *testing.T) {
	var model trialBaseline
	path := trialPath{path: routing.ScopedNativeRankCandidate{Identity: "exit"}}
	store := func(s string, at int64) {
		model.add(path, trialDelivery{target: s, attempt: s, end: at, until: 100, first: 20, whole: 29})
	}
	store("one", 10)
	old := model
	store("one", 11)
	store("one", 5)
	if old.lookup(path).samples[0].end != 10 || model.lookup(path).samples[0].end != 11 || model.lookup(path).n != 1 {
		t.Fatal("repeated target voted again or old view changed")
	}
	for i := range trialPeers {
		store(fmt.Sprint(i), int64(i+12))
	}
	if model.lookup(path).n != trialPeers {
		t.Fatal("unbounded")
	}
	v := runtimeEnhancementTargetLearningView{entries: make(map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry), baseline: &model}
	k := path.scope.key
	k.Target.Value = "0"
	chain := RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"exit"}}
	r := runtimeScopedResponseStart{CandidateIdentity: "exit", AttemptID: "0", StartedAtUnixMS: 1, interactionEnd: 12, ValidUntilUnixMS: 130, chain: runtimeScopedNativeChainCapture{metadata: chain}}
	v.entries[k] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, completedPassive: &runtimeCompletedPassiveHealth{responseStarts: []runtimeScopedResponseStart{r}}}
	if v.bounds(path, "other", 13, chain).count != 1 || v.bounds(path, "0", 13, chain).count != 0 || v.bounds(path, "other", 100, chain).count != 0 ||
		v.bounds(path, "other", 10, chain).count != 0 || v.bounds(path, "other", 13, RuntimeEnhancementTargetNativeChainMetadata{}).count != 0 {
		t.Fatal("bad scope, clock, chain or expiry")
	}
	for n := 0; n < routing.MaxRoutePlanCandidates-1; {
		key := path
		key.path.Identity = fmt.Sprint(n, len(key.path.Identity))
		for key.index() != path.index() {
			key.path.Identity += "x"
		}
		model.add(key, trialDelivery{target: "other", end: 14})
		n++
	}
	if model.lookup(path) == nil {
		t.Fatal("a colliding candidate displaced the whole group")
	}
	delete(v.entries, k)
	if v.bounds(path, "other", 13, chain).count != 0 {
		t.Fatal("cleared delivery reused")
	}
}

func BenchmarkTrialWindowLoad(b *testing.B) {
	var p trialPacer
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		var i int64
		for pb.Next() {
			i++
			tk, ok := p.reserve(1, uint64(i%16+1), 1+i/256, 0, trialUnknown, 1)
			tk.settle(ok)
		}
	})
}

func TestTrialWindowsSeparateHashCollisionsAndConserveAdmission(t *testing.T) {
	var p trialPacer
	key := func(i int) uint64 { return 7 + uint64(i*len(p)) }
	for i := range len(trialSet{}) {
		grant, ok := p.reserve(key(i), 1, 10, 0, trialUnknown, 1)
		if !ok {
			t.Fatalf("group %d denied due to collision", i)
		}
		grant.settle(true)
		grant.settle(false)
		if _, ok = p.reserve(key(i), 2, 11, 0, trialUnknown, 1); ok {
			t.Fatal("second target escaped through a collision or late refund")
		}
	}
	if _, ok := p.reserve(key(4), 3, 12, 0, trialUnknown, 1); ok {
		t.Fatal("saturated bucket bypassed pacing")
	}
	if _, ok := p.reserve(key(4), 3, 12, 0, trialIndependent, 1); !ok {
		t.Fatal("known fast target held by saturation")
	}
	var count [4]atomic.Int64
	var wg sync.WaitGroup
	for i := range 128 {
		wg.Go(func() {
			k := i % 4
			ticket, ok := p.reserve(key(k), uint64(i+3), trialSpanMS+222, 0, trialUnknown, 1)
			if ok {
				ticket.settle(true)
				count[k].Add(1)
			}
		})
	}
	wg.Wait()
	for i := range count {
		if n := count[i].Load(); n != 1 {
			t.Fatalf("group %d got %d new seats", i, n)
		}
	}
}

func TestTrialCostDoesNotIgnoreAdverseReceiptsOnSlowNetwork(t *testing.T) {
	slow := trialRange{1, 800, 904}
	if (trialDemand{completed: slow}).pace(trialRange{}, trialRange{2, 1300, 1800}) != trialCostly {
		t.Fatal("two qualified slower results ignored")
	}
	if (trialDemand{completed: slow}).pace(trialRange{}, trialRange{1, 1300, 1800}) != trialIndependent {
		t.Fatal("one unrelated site suppressed a slow target")
	}
}

func TestTrialBaselineLateReceiptUsesOriginalIntervalOnly(t *testing.T) {
	key := trialPath{scope: trialScope{original: "origin", family: "v4"}, path: routing.ScopedNativeRankCandidate{Identity: "origin"}}
	chain := RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"exit"}}
	var b trialBaseline
	k := key.scope.key
	k.Target.Value = "peer"
	v := runtimeEnhancementTargetLearningView{entries: make(map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry), baseline: &b}
	p := &runtimeCompletedPassiveHealth{}
	proof := routing.TargetEvidenceRecord{Key: routing.TargetEvidenceKey{Level: routing.TargetEvidenceBidirectional}}
	for i, start := range []int64{10, 12, 60} {
		id := fmt.Sprint("attempt", i)
		elapsed := uint32(20 + i)
		end := start + int64(elapsed)
		b.add(key, trialDelivery{target: k.Target.Value, attempt: id, end: end, until: 120, first: elapsed, whole: elapsed})
		r := runtimeScopedResponseStart{CandidateIdentity: key.path.Identity, interactionOriginal: key.scope.original, interactionFamily: key.scope.family, AttemptID: id, StartedAtUnixMS: start, ObservedAtUnixMS: end, interactionEnd: end, ElapsedMS: elapsed, ValidUntilUnixMS: 120, chain: runtimeScopedNativeChainCapture{metadata: chain}}
		p.responseStarts = append(p.responseStarts, r)
		proof.Events = append(proof.Events, routing.TargetObservation{RequestID: id, Outcome: routing.TargetEvidenceSuccess, StartedAtUnixMS: start, ObservedAtUnixMS: end, ValidUntilUnixMS: 115})
	}
	p.snapshot.Records = []routing.TargetEvidenceRecord{proof}
	v.entries[k] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, candidates: []routing.ScopedNativeRankCandidate{key.path}, paths: []routing.BoundPathRef{{}}, completedPassive: p}
	overlap := func(start, end int64) int { return v.concurrentOriginals(key, "mine", 90, chain, start, end) }
	if got := v.bounds(key, "mine", 90, chain); got.count != 1 || got.low != 22 || got.high != 22 {
		t.Fatal("older exchanges changed current speed", got)
	}
	if overlap(10, 31) != 1 || overlap(1, 10) != 0 || overlap(33, 60) != 0 || overlap(60, 61) != 1 ||
		overlap(30, 30) != 0 || overlap(10, 91) != 0 || v.concurrentOriginals(key, "peer", 90, chain, 10, 31) != 0 ||
		v.concurrentOriginals(key, "mine", 90, RuntimeEnhancementTargetNativeChainMetadata{}, 10, 31) != 0 ||
		v.concurrentOriginals(key, "mine", 115, chain, 10, 31) != 0 {
		t.Fatal("overlap lost, duplicated, out of scope, adjacent or stale")
	}
	for _, change := range []func(*runtimeScopedResponseStart){
		func(r *runtimeScopedResponseStart) { r.explored = true },
		func(r *runtimeScopedResponseStart) { r.interactionFamily = "v6" },
		func(r *runtimeScopedResponseStart) { r.interactionDNSUntil = 90 },
		func(r *runtimeScopedResponseStart) { r.AttemptID = "unknown" },
		func(r *runtimeScopedResponseStart) { r.ValidUntilUnixMS = 90 },
		func(r *runtimeScopedResponseStart) { r.interactionEnd = 0 },
	} {
		original := p.responseStarts[0]
		change(&p.responseStarts[0])
		if overlap(10, 12) != 0 {
			t.Fatal("reused invalidated peer")
		}
		p.responseStarts[0] = original
	}
	p.snapshot.Records = nil
	if overlap(10, 31) != 0 {
		t.Fatal("timestamps alone supplied evidence")
	}
}

// A first byte has an exact waiting time even if the flow has not yet
// produced a short close. Exercise the real opening reservation with the
// ordinary discovery seat occupied by another target in the same scope.
func TestTrialPaceBoundedOpeningBeforeTerminal(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, scenario := range []string{"long", "ordinary", "stale", "other chain", "other source", "another receipt", "changed phase", "cancelled", "closed"} {
			t.Run(fmt.Sprint(direct, "/", scenario), func(t *testing.T) {
				p, e, f, x := responseMeasurementFixture(t)
				if direct {
					p, e, f, x = directShortFixture(t)
				}
				now := x.ObservedAtUnixMS
				x.Kind = "transport_progress"
				x.Query.Target.DNSValidUntilUnixMS = now + 120000
				x.UploadBytes, x.DownloadBytes = 116, 226
				x.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, UploadEndBytes: 116, DownloadEndBytes: 226}}
				e.nativeAuthenticated = true
				r := e.responseStarts[len(e.responseStarts)-1]
				r.AttemptID, r.CandidateIdentity = x.AttemptID, x.CandidateIdentity
				r.interactionOriginal, r.interactionFamily = x.Query.OriginalCandidateIdentity, x.Query.SpeedDestination.Family
				r.InitialDataMS, r.ElapsedMS = 0, 853
				if scenario == "ordinary" {
					r.ElapsedMS = 604
				}
				r.StartedAtUnixMS, r.ObservedAtUnixMS = now-int64(r.ElapsedMS), now
				r.ValidUntilUnixMS = now + 150000
				f.facts.StartedAtUnixMS = r.StartedAtUnixMS
				e.responseStarts = []runtimeScopedResponseStart{r}
				e = p.stageShortExploration(e, f, x, now, nil)
				o := e.shortOffer
				if o == nil || o.serial == nil || o.serial.openings != 1 || !o.firstMeasurement || o.coverage.ordinal != 1 {
					t.Fatal("no single authorized opening")
				}
				key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
				registry := new(runtimeScopedSelectionStore)
				q := RuntimeEnhancementTargetSelectionAdmissionFacts{Query: x.Query}
				active := runtimeScopedSelectionTicket{learner: p, lease: f.lease, store: registry, key: key, facts: q, captures: map[string]runtimeScopedNativeChainCapture{r.CandidateIdentity: r.chain}}
				key.Target.Value = "independent.example"
				occupied := runtimeScopedSelectionTicket{store: registry, key: key, facts: q}
				if !occupied.trialTurn(nil, o.coverage.source, o.candidate, trialDemand{}, now, nil, func() bool { return true }) {
					t.Fatal("could not occupy first seat")
				}
				switch scenario {
				case "stale":
					e.responseStarts[0].ValidUntilUnixMS = now + 1
				case "other chain":
					e.responseStarts[0].chain.metadata.AdapterChain = []string{"different"}
				case "other source":
					e.responseStarts[0].interactionOriginal = "unrelated"
				case "another receipt":
					e.responseStarts[0].AttemptID = "unrelated"
				case "changed phase":
					e.responseStarts[0].InitialDataMS = 1200
				case "cancelled":
					o.claimedAt.Store(-1)
				case "closed":
					e.responseStarts[0].interactionEnd = now + 1
				}
				ok := active.claimShort(t.Context(), nil, &e, now+3500)
				if ok != (scenario == "long" || scenario == "closed") || ok && active.claimShort(t.Context(), nil, &e, now+3500) {
					t.Fatalf("claim=%v, paced=%v, opportunity lost or duplicated", ok, active.paced)
				}
				if e.shortBudget.Reserved[e.candidateIndex(o.candidate)] != 1 {
					t.Fatal("budget changed")
				}
			})
		}
	}
}
