package appservice

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Leave one authorized opening unused. Later visits carry new evidence,
// not a second publication of that opening's flow or a restored budget.
func unusedOpeningFixture(t *testing.T) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	return unusedOpeningWithInterval(t, 36_000)
}

func unusedOpeningWithInterval(t *testing.T, gap int64) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	p, e, f, x := pacedResponseFixture(t, gap)
	now := x.ObservedAtUnixMS
	first := e.responseStarts[0]
	rest := slices.Clone(e.responseStarts[1:])
	e.responseStarts = e.responseStarts[:1:1]
	f.facts.StartedAtUnixMS = first.StartedAtUnixMS
	x.AttemptID, x.ObservedAtUnixMS = first.AttemptID, first.ObservedAtUnixMS
	e = p.stageShortExploration(e, f, x, x.ObservedAtUnixMS, nil)
	if e.shortOffer == nil || e.shortOffer.candidate != "DIRECT" || e.shortBudget.Reserved[2] != 1 || e.shortOffer.until >= now {
		t.Fatal("missing isolated opening")
	}
	e.responseStarts = append(e.responseStarts, rest...)
	x.AttemptID, x.ObservedAtUnixMS = rest[2].AttemptID, now
	f.facts.StartedAtUnixMS = rest[2].StartedAtUnixMS
	return p, e, f, x
}

func TestCoverageMissDoesNotStrandAuthorizedBranch(t *testing.T) {
	p, e, f, x := unusedOpeningFixture(t)
	prior, b, now := e.shortOffer, e.shortBudget, x.ObservedAtUnixMS
	out := p.stageShortExploration(e, f, x, now, nil)
	next := out.shortOffer
	if next == nil || next == prior || next.candidate != "DIRECT" || next.issued != now || next.until <= now || next.serial == nil || next.serial.cadence != measureFirstReply {
		t.Fatalf("a missed opening prevented a new comparison of the unmeasured direction: %+v", next)
	}
	if out.shortBudget.StartedUnixMS != b.StartedUnixMS || !slices.Equal(out.shortBudget.Reserved, []uint16{0, 0, 1}) || out.shortBudget.Rechecks != 0 {
		t.Fatalf("moved the window or charged twice: %+v", out.shortBudget)
	}
	var writer learningWriter
	writer.stageCoverage(prior, next)
	writer.sealCoverage()
	key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: out}})
	before := learningCounts.reusedSlotClaimed.Load()
	var n atomic.Int32
	var group sync.WaitGroup
	for range 16 {
		group.Go(func() {
			if prior.claim(t.Context(), prior.issued+1) {
				t.Error("stale reader spent replaced opening")
			}
			if p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+36_000) != nil {
				n.Add(1)
			}
		})
	}
	group.Wait()
	if n.Load() != 1 || learningCounts.reusedSlotClaimed.Load() != before+1 {
		t.Fatalf("got %d consumers for one live debit", n.Load())
	}
}

func TestCoverageMissNeverInfersCreditFromMissingResults(t *testing.T) {
	for _, mode := range []string{"spent", "cancelled", "background", "restored", "different original", "newer race", "other phase", "revoked", "lost source", "stale demand", "recovered", "bulk", "late close", "expired demand"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := unusedOpeningFixture(t)
			o, now := e.shortOffer, x.ObservedAtUnixMS
			switch mode {
			case "spent":
				o.claimedAt.Store(o.issued + 1)
			case "cancelled":
				o.claimedAt.Store(-1)
			case "background":
				o.backgroundStarted.Store(true)
			case "restored":
				e.shortOffer = nil
			case "different original":
				o.original = "HK"
			case "newer race":
				e.tlsLost = 1 << 2
				e.tlsComparedAt[2] = o.until + 1
			case "other phase":
				o.measure = measureInitialData
			case "revoked":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "lost source":
				e.nativeAuthenticated = false
			case "stale demand":
				now += observationFreshnessMS + 1
			case "recovered":
				e.responseStarts[1].ElapsedMS = 60
			case "bulk":
				x.ClosedBulkProgress = true
			case "late close":
				x.Kind = "transport_closed"
				x.Windows[0].Terminal = true
				f.facts.StartedAtUnixMS = e.responseStarts[0].StartedAtUnixMS
				x.AttemptID = e.responseStarts[0].AttemptID
			case "expired demand":
				e.responseStarts[2].ValidUntilUnixMS = now
			}
			out := p.stageShortExploration(e, f, x, now, nil)
			if next := out.shortOffer; next != nil && next != o && next.candidate == "DIRECT" {
				t.Fatal("spent or invalidated budget reused")
			}
			if out.shortBudget.Reserved[2] != 1 {
				t.Fatal("lost debit")
			}
		})
	}
}

func TestPacedVisitsGroupOnlyConsistentOverlappingReplies(t *testing.T) {
	for _, mode := range []string{"steady", "late parallel", "fast sibling", "invalid phase", "new visit", "trial sibling", "one burst", "changed chain", "shorter lifetime", "only three"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := pacedResponseFixture(t, 36_000)
			now := x.ObservedAtUnixMS
			for i, original := range slices.Clone(e.responseStarts) {
				peer := original
				peer.AttemptID = fmt.Sprintf("parallel-%d", i)
				peer.StartedAtUnixMS -= 10
				peer.ObservedAtUnixMS -= 10
				if i == 1 {
					switch mode {
					case "fast sibling":
						peer.ElapsedMS = 60
						peer.ObservedAtUnixMS = peer.StartedAtUnixMS + 60
					case "invalid phase":
						peer.InitialDataMS = 600
					case "trial sibling":
						peer.explored = true
					case "changed chain":
						peer.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("US", 2))
					case "shorter lifetime":
						peer.ValidUntilUnixMS = now + 19_000
					}
				}
				e.responseStarts = append(e.responseStarts, peer)
			}
			switch mode {
			case "only three":
				e.responseStarts = slices.Delete(e.responseStarts, 4, 5)
				e.responseStarts = e.responseStarts[1:]
			case "one burst":
				for i := range e.responseStarts {
					e.responseStarts[i].StartedAtUnixMS = now - 560
					e.responseStarts[i].ObservedAtUnixMS = now - 20
				}
			}
			out := p.stageShortExploration(e, f, x, now, nil)
			o := out.shortOffer
			if mode != "steady" && mode != "late parallel" && mode != "new visit" && mode != "shorter lifetime" {
				if o != nil || out.shortBudget != nil {
					t.Fatal("overlap or contradictory evidence counted as independent demand")
				}
				return
			}
			if o == nil || o.candidate != "DIRECT" || o.serial == nil || o.serial.cadence != measureFirstReply {
				t.Fatal("missed four independent visits")
			}
			if mode == "shorter lifetime" && o.until != now+19_000 {
				t.Fatal("ignored a member's deadline")
			}
			if mode == "late parallel" || mode == "new visit" {
				row := e.responseStarts[3]
				row.AttemptID = "late"
				row.StartedAtUnixMS += 30
				if mode == "new visit" {
					row.StartedAtUnixMS = now + 1000
				}
				row.ObservedAtUnixMS = row.StartedAtUnixMS + 600
				row.ElapsedMS = 600
				out.responseStarts = append(slices.Clone(out.responseStarts), row)
			}
			if got := o.serial.pacedDeadline(scopedResponseStartSamples(out, "US", now+8_000, true), nil, now+8_000); (got >= o.until) != (mode != "new visit") {
				t.Fatalf("deadline %d, original %d", got, o.until)
			}
		})
	}
}

func TestShortCoverageReportsFastReplyWithoutSettlingTheTrial(t *testing.T) {
	p, e, f, x := shortExplorationFixture(t)
	now := x.ObservedAtUnixMS
	e = p.stageShortExploration(e, f, x, now, nil)
	o := e.shortOffer
	if o == nil || o.measure != measureNone || !o.claim(t.Context(), now+1) {
		t.Fatal("no ordinary short trial")
	}
	ticket := RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{observation: measureFirstReply, shortOffer: o}}
	if after, block := ticket.ResponseObservation(); after != time.Nanosecond || block {
		t.Fatal("a fast reply would wait for the idle socket to close")
	}
	progress := shortAttemptFacts(o, "short", "transport_progress", now+50)
	e.observeShortAttempt(shortAttemptReceipt{offer: o}, progress)
	if !e.awaitingShortResult(now + 51) {
		t.Fatal("first reply impersonated a terminal")
	}
}

func TestPacedSlowServingMemberChecksBothEndpoints(t *testing.T) {
	for _, mode := range []string{"member", "missing member", "withdrawn member", "withdrawn direction", "grant changed", "unhealthy source", "changed generation", "unapproved source", "original direct", "return to direct", "return to proxy", "reordered"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := pacedResponseFixture(t, 35_000)
			serving, want := "HK", "DIRECT"
			if mode == "original direct" || mode == "return to direct" {
				rows := e.responseStarts
				p, e, f, x = directShortFixture(t)
				e.responseStarts = rows
				e.nativeAuthenticated = true
				x.Kind = "transport_progress"
				x.UploadBytes = 600
				x.DownloadBytes = 3400
				x.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, UploadEndBytes: 600, DownloadEndBytes: 3400}}
				serving, want = e.candidates[0].Identity, e.candidates[1].Identity
				if mode == "return to direct" {
					serving, want = want, serving
				}
			}
			if mode == "return to proxy" {
				serving, want = "DIRECT", "US"
			}
			if mode == "unapproved source" {
				serving = "UNAPPROVED"
			}
			if mode == "reordered" {
				e.candidates = slices.Clone(e.candidates)
				slices.Reverse(e.candidates)
			}
			now := x.ObservedAtUnixMS
			x.CandidateIdentity = serving
			x.Selection.SelectedCandidateIdentity = serving
			f.facts.StartedAtUnixMS = e.responseStarts[3].StartedAtUnixMS
			chain, ok := scopedNativeChainCapture(scopedChainCustodyForTest(serving, 1))
			if !ok {
				t.Fatal("no source")
			}
			for j := range e.responseStarts {
				e.responseStarts[j].CandidateIdentity = serving
				e.responseStarts[j].chain = chain
			}
			if mode == "withdrawn member" {
				f.lease.private.binding.Permissions.WithinOriginalGroup = new(bool)
			}
			if mode == "withdrawn direction" {
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			}
			out := p.stageShortExploration(e, f, x, now, nil)
			o := out.shortOffer
			if mode == "withdrawn member" || mode == "withdrawn direction" || mode == "unapproved source" {
				if o != nil || out.shortBudget != nil {
					t.Fatal("unauthorized comparison was charged")
				}
				return
			}
			if o == nil || o.candidate != want || o.serial == nil || o.serial.source != serving || o.original != x.Query.OriginalCandidateIdentity {
				t.Fatalf("wrong comparison %+v", o)
			}
			health := RuntimeEnhancementTargetHealth{}
			group := []string{"US", "HK"}
			allowed := true
			switch mode {
			case "missing member":
				group = group[:1]
				allowed = false
			case "grant changed":
				f.lease.private.binding.Permissions.WithinOriginalGroup = new(bool)
				allowed = false
			case "unhealthy source":
				health.Health = []routing.ScopedNativeRankHealth{{Identity: serving, Health: routing.PathHealth{State: routing.PathHealthQuarantined}}}
				allowed = false
			case "changed generation":
				e.responseStarts[2].chain = runtimeScopedNativeChainCapture{}
				allowed = false
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: out}})
			got := p.claimShortExploration(t.Context(), f.lease, key, x.Query, group, health, now+35_000)
			if (got != nil) != allowed {
				t.Fatalf("claim %t, want %t", got != nil, allowed)
			}
		})
	}
}

func TestPacedConcurrentTrialNeedsFourFullSourceVisits(t *testing.T) {
	for _, mode := range []string{"steady", "only three", "slow peer", "older peer", "current peer", "fast sibling", "newer phase", "late trial", "stale generation"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := pacedResponseFixture(t, 32_000)
			now := x.ObservedAtUnixMS
			peer := e.responseStarts[2]
			peer.CandidateIdentity = "DIRECT"
			peer.AttemptID = "trial"
			peer.explored = true
			peer.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("DIRECT", 1))
			peer.ElapsedMS = 45
			switch mode {
			case "only three":
				e.responseStarts = e.responseStarts[1:]
			case "slow peer":
				peer.ElapsedMS = 460
			case "older peer":
				peer.StartedAtUnixMS = e.responseStarts[0].StartedAtUnixMS - 15000
			case "current peer":
				peer.StartedAtUnixMS = e.responseStarts[3].StartedAtUnixMS
			case "fast sibling":
				e.responseStarts[0].ElapsedMS = 45
			case "newer phase":
				peer.InitialDataMS = 100
			case "late trial":
				peer.StartedAtUnixMS = now - 50
			case "stale generation":
				e.responseStarts[0].chain = runtimeScopedNativeChainCapture{}
			}
			peer.ObservedAtUnixMS = peer.StartedAtUnixMS + int64(peer.ElapsedMS)
			e.responseStarts = append(e.responseStarts, peer)
			e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 110_000, Reserved: []uint16{0, 0, 1}}
			out := p.stageShortExploration(e, f, x, now, nil)
			o := out.shortOffer
			want := mode == "steady" || mode == "current peer"
			if (o != nil && o.candidate == "DIRECT") != want {
				t.Fatalf("unexpected comparison: %+v", o)
			}
			if want && out.shortBudget.Reserved[2] != 2 {
				t.Fatal("confirmation must pay exactly one debit")
			}
		})
	}
}

func TestPacedHorizonFollowsVisitsButNeverExtendsReceipts(t *testing.T) {
	for _, gap := range []int64{25_000, 49_000, 56_000, 60_000, 70_000} {
		p, e, f, x := pacedResponseFixture(t, gap)
		now := x.ObservedAtUnixMS
		out := p.stageShortExploration(e, f, x, now, nil)
		o := out.shortOffer
		if o == nil || o.until <= now+gap+5050 || o.until > now+2*shortSlowRetryMS || o.until > e.responseStarts[0].ValidUntilUnixMS {
			t.Fatalf("gap %d: %+v", gap, o)
		}
		if gap < 50_000 && o.until > now+shortSlowRetryMS {
			t.Fatal("normal lifetime unnecessarily increased")
		}
		x.Query.Target.DNSValidUntilUnixMS = now + 24_000
		again := p.stageShortExploration(e, f, x, now, nil)
		if again.shortOffer == nil || again.shortOffer.until != now+24_000 {
			t.Fatal("went past DNS lifetime")
		}
	}
}

// The slow last member of a burst can finish after the third successful
// trial. Its new offer is not a reason to use a fourth, unmeasured route
// when the next request's actual scores now favor the measured winner.
func TestPacedDiscoveryYieldsToCurrentWinner(t *testing.T) {
	for _, mode := range []string{"direct wins", "original still wins", "covered proxy wins"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := pacedResponseFixture(t, 32_000)
			now, q := x.ObservedAtUnixMS, x.Query
			peer := "DIRECT"
			expectedTrial := "HK"
			if mode == "covered proxy wins" {
				peer, expectedTrial = "HK", "DIRECT"
			}
			chain, _ := scopedNativeChainCapture(scopedChainCustodyForTest(peer, 1))
			for i := range 3 {
				v := e.responseStarts[i+1]
				v.AttemptID = fmt.Sprintf("measured%d", i)
				v.CandidateIdentity = peer
				v.chain = chain
				v.explored = true
				v.ElapsedMS = 55
				v.ObservedAtUnixMS = v.StartedAtUnixMS + 55
				e.responseStarts = append(e.responseStarts, v)
			}
			e = p.stageShortExploration(e, f, x, now, nil)
			o := e.shortOffer
			if o == nil || o.candidate != expectedTrial || o.serial == nil {
				t.Fatalf("missing concurrent comparison: %+v", o)
			}
			key := runtimeEnhancementLearningKey{Target: q.Target.Identity}
			view := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}}
			p.cache.view.Store(view)
			ranker, err := routing.PrepareScopedNativeRank(p.profile, p.generation, p.collection.private.planning.Behavior, q.Candidates)
			if err != nil {
				t.Fatal(err)
			}
			match, err := routing.RoutePlanTargetMatchKey(q.Target.Identity)
			if err != nil {
				t.Fatal(err)
			}
			ticket := runtimeScopedSelectionTicket{learner: p, key: key, lease: f.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
			input := routing.ScopedNativeRankInput{Network: p.network, NowUnixMS: now, ValidUntilUnixMS: now + 12_000, MatchKey: match, ProfileFallbackProtocol: routing.TargetTCP, OriginalGroup: []string{"US", "HK"}, HealthObservedAtUnixMS: now, HealthValidUntilUnixMS: now + 11_000}
			for _, id := range []string{peer, "US"} {
				wait := uint32(680)
				if (id == peer) == (mode != "original still wins") {
					wait = 55
				}
				input.Health = append(input.Health, routing.ScopedNativeRankHealth{Identity: id, Health: routing.PathHealth{ContextID: p.network.OpaqueID, State: routing.PathHealthHealthy, AvailabilityConfidenceBPS: 8500, LastObservedUnixMS: now, EvidenceCount: 3, ResponseStartSampleCount: 3, ResponseStartWaitingP50MS: wait}})
			}
			ordinary, err := ranker.Rank(input)
			if err != nil {
				t.Fatal(err)
			}
			want := peer
			if mode == "original still wins" {
				want = "US"
			}
			if ordinary.OrderedCandidateIdentities[0] != want {
				t.Fatal("unexpected ordinary order", ordinary.OrderedCandidateIdentities)
			}
			ranked, m, err := ticket.rankWithMeasurements(t.Context(), ranker, input, RuntimeEnhancementTargetHealth{Health: input.Health}, selectionEvidence{view: view, through: now + 5050})
			if err != nil {
				t.Fatal(err)
			}
			if mode == "original still wins" {
				if m.offer != o || ranked.OrderedCandidateIdentities[0] != expectedTrial {
					t.Fatal("current demand suppressed")
				}
			} else if m.offer != nil || ranked.OrderedCandidateIdentities[0] != want || o.claimedAt.Load() > 0 || ranked.Plan.ReasonCode != ordinary.Plan.ReasonCode {
				t.Fatalf("old demand displaced %s with %s (%s)", want, ranked.OrderedCandidateIdentities[0], ranked.Plan.ReasonCode)
			}
		})
	}
}

func TestPacedInvalidPeerDoesNotBlockOtherCandidates(t *testing.T) {
	for _, kind := range []string{"ordinary", "phase", "out-of-window", "eligible", "restricted"} {
		t.Run(kind, func(t *testing.T) {
			p, e, f, x := pacedResponseFixture(t, 32_000)
			now := x.ObservedAtUnixMS
			other := e.responseStarts[2]
			other.AttemptID = "other"
			other.CandidateIdentity = "DIRECT"
			other.explored = true
			other.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("DIRECT", 1))
			other.ElapsedMS = 35
			other.StartedAtUnixMS += 16_000
			switch kind {
			case "ordinary":
				other.explored = false
			case "phase":
				other.InitialDataMS = 350
			case "out-of-window":
				other.StartedAtUnixMS = now - 175_000
			case "restricted":
				other.explored = false
				f.lease.private.binding.Permissions.WithinOriginalGroup = new(bool)
			}
			other.ObservedAtUnixMS = other.StartedAtUnixMS + 35
			e.responseStarts = append(e.responseStarts, other)
			out := p.stageShortExploration(e, f, x, now, nil)
			o := out.shortOffer
			if kind == "restricted" {
				if o != nil || out.shortBudget != nil {
					t.Fatal("unapproved member used")
				}
				return
			}
			want := "HK"
			if kind == "eligible" {
				want = "DIRECT"
			}
			if o == nil || o.candidate != want || out.shortBudget.Reserved[e.candidateIndex(want)] != 1 {
				t.Fatalf("lost eligible comparison for %s: %+v", want, o)
			}
		})
	}
}

// The first offer is good for only 30 seconds. Missing that visit
// should not force two more ~700 ms interactions simply to discover
// the exact same unmeasured route.
func TestPacedMissedOpeningUsesTwoSevereVisitsOnce(t *testing.T) {
	for _, mode := range []string{"two", "parallel", "late parallel", "faster", "mixed first", "body", "different generation", "no debit", "lost offer", "first used", "cancelled", "background", "changed scope", "changed before claim", "newer ordinary", "race", "late", "missing issuer"} {
		t.Run(mode, func(t *testing.T) {
			// The second visit must now miss even the longer severe opening.
			const gap = 65_000
			p, e, f, x := unusedOpeningWithInterval(t, gap)
			old, b := e.shortOffer, e.shortBudget
			e.responseStarts = e.responseStarts[:2:2]
			second := &e.responseStarts[1]
			x.ObservedAtUnixMS = second.ObservedAtUnixMS + 3
			x.AttemptID = second.AttemptID
			f.facts.StartedAtUnixMS = second.StartedAtUnixMS
			now := x.ObservedAtUnixMS
			switch mode {
			case "parallel", "mixed first":
				z := e.responseStarts[0]
				z.AttemptID = "overlap"
				z.StartedAtUnixMS++
				z.ObservedAtUnixMS++
				if mode == "mixed first" {
					z.ElapsedMS = 300
				}
				e.responseStarts = append(e.responseStarts, z)
			case "faster":
				second.ElapsedMS = 495
			case "body":
				second.InitialDataMS = 680
			case "different generation":
				second.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("US", 2))
			case "no debit":
				e.shortBudget = nil
			case "lost offer":
				e.shortOffer = nil
			case "first used":
				old.claimedAt.Store(old.issued + 1)
			case "cancelled":
				old.claimedAt.Store(-1)
			case "background":
				old.backgroundStarted.Store(true)
			case "changed scope":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "race":
				e.tlsComparedAt[1] = now - 1000
			case "late":
				now += observationFreshnessMS
			case "missing issuer":
				e.responseStarts[0].AttemptID = "unrelated"
			}
			out := p.stageShortExploration(e, f, x, now, nil)
			o := out.shortOffer
			switch mode {
			case "two", "parallel", "late parallel", "changed before claim", "newer ordinary":
			default:
				if o != nil && o != old {
					t.Fatal("ineligible visit obtained a new offer")
				}
				return
			}
			if o == nil || o == old || out.shortBudget != b || !o.firstMeasurement || o.candidate != old.candidate || o.until > second.ObservedAtUnixMS+gap+gap/5 || b.Reserved[2] != 1 {
				t.Fatalf("missing new evidence on the existing debit: %+v", o)
			}
			if mode == "late parallel" || mode == "newer ordinary" {
				z := out.responseStarts[1]
				z.AttemptID = "later"
				z.StartedAtUnixMS += 15
				z.ObservedAtUnixMS += 15
				if mode == "newer ordinary" {
					z.StartedAtUnixMS += 2000
					z.ObservedAtUnixMS += 2000
				}
				out.responseStarts = append(out.responseStarts, z)
			}
			if mode == "changed before claim" {
				out.responseStarts[0].ElapsedMS = 310
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: out}})
			got := p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+36_000)
			want := mode != "changed before claim" && mode != "newer ordinary"
			if (got != nil) != want {
				t.Fatalf("claim %t want %t", got != nil, want)
			}
		})
	}
}

func TestCoverageExcludesUnavailablePathsBeforeSpending(t *testing.T) {
	for _, kind := range []string{"refused", "cooling", "healthy again", "expired", "other target", "none left", "reviewed sibling"} {
		t.Run(kind, func(t *testing.T) {
			p, e, f, x := pacedResponseFixture(t, 32_000)
			now := x.ObservedAtUnixMS
			e.paths = []routing.BoundPathRef{{Name: "US"}, {Name: "HK"}, {Name: "DIRECT"}}
			target := x.Query.Target.Identity
			k := routing.TargetEvidenceKey{Level: routing.TargetEvidenceDial, Path: e.paths[2], Target: target}
			s := routing.TargetEvidenceSummary{State: routing.TargetEvidenceDegraded, FailureCount: 1, ConsecutiveFailures: 1, LastObservedUnixMS: now - 4100, ValidUntilUnixMS: now + 30000}
			r := routing.TargetEvidenceRecord{Summary: s, Key: k, Events: []routing.TargetObservation{{Key: k, Outcome: routing.TargetEvidenceFailure, FailureCode: "dial_refused", ObservedAtUnixMS: now - 4100, ValidUntilUnixMS: now + 30000}}}
			want := "HK"
			switch kind {
			case "cooling":
				r.Summary.State = routing.TargetEvidenceCooling
				r.Summary.CooldownUntilUnixMS = now + 10000
				r.Summary.FailureCount = 2
			case "healthy again":
				k.Level = routing.TargetEvidenceBidirectional
				e.snapshot.Records = append(e.snapshot.Records, routing.TargetEvidenceRecord{Key: k, Summary: routing.TargetEvidenceSummary{State: routing.TargetEvidenceAvailable, SuccessCount: 1, ConfidenceBPS: 8500, LastObservedUnixMS: now - 10, ValidUntilUnixMS: now + 40000}, Events: []routing.TargetObservation{{Key: k, Outcome: routing.TargetEvidenceSuccess, StartedAtUnixMS: now - 500, ObservedAtUnixMS: now - 10, ValidUntilUnixMS: now + 40000}}})
				want = "DIRECT"
			case "expired":
				r.Summary.ValidUntilUnixMS = now
				want = "DIRECT"
			case "other target":
				r.Key.Target.Port++
				want = "DIRECT"
			case "none left":
				f.lease.private.binding.Permissions.WithinOriginalGroup = new(bool)
				want = ""
			case "reviewed sibling":
				x.Query.OriginalCandidateIdentity = "HK"
				r.Key.Path = e.paths[1]
				want = "DIRECT"
			}
			e.snapshot.Records = append(e.snapshot.Records, r)
			out := p.stageShortExploration(e, f, x, now, nil)
			if want == "" {
				if out.shortOffer != nil || out.shortBudget != nil {
					t.Fatal("ineligible branch used budget")
				}
				return
			}
			if out.shortOffer == nil || out.shortOffer.candidate != want || out.shortBudget.Reserved[slices.Index(e.paths, r.Key.Path)] != 0 && want == "HK" {
				t.Fatalf("wrong eligible branch, want %s got %+v", want, out.shortOffer)
			}
		})
	}
}
