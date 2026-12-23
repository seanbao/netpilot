package appservice

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func collectionTestStream(t *testing.T, c *currentScopedCollection, id string) *RuntimeEnhancementTargetFlow {
	t.Helper()
	a := c.admission(c.occurrence, id, 0, nil)
	a.facts.Selection = &RuntimeEnhancementTargetSelectionFacts{ActualAttemptLane: "rank_selected", RankBasis: string(routing.RoutePlanReasonTransferCollection), SelectedCandidateIdentity: a.facts.CandidateIdentity}
	flow, err := c.f.learner.AdmitEstablishedFlow(a)
	if err != nil || flow == nil || !flow.Current() {
		t.Fatal("admit baseline stream", err)
	}
	return flow
}

func collectionTestClose(c *currentScopedCollection, f *RuntimeEnhancementTargetFlow, down int64, failed bool) *enhancementLearningTestWitness {
	x := cloneScopedTransferFacts(f.private.facts)
	end := c.f.clock.Add(25)
	x.Kind, x.Flow, x.CloseFailed = "transport_closed", f, failed
	x.ObservedAtUnixMS, x.ObservedUnixNS = end, end*1_000_000
	x.UploadBytes, x.DownloadBytes = 256, uint64(down)
	x.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, Terminal: true, StartedUnixNS: x.StartedUnixNS, ObservedUnixNS: x.ObservedUnixNS, ElapsedNS: x.ObservedUnixNS - x.StartedUnixNS, UploadEndBytes: 256, DownloadEndBytes: down}}
	return &enhancementLearningTestWitness{lease: f.private.lease, current: true, facts: x}
}

func collectionTestFinish(t *testing.T, c *currentScopedCollection, f *RuntimeEnhancementTargetFlow, down int64, failed bool) {
	t.Helper()
	scopedTransferSettleOriginalTerminalForTest(t, c.f.learner, f, collectionTestClose(c, f, down, failed))
}

func requireInitialCollection(t *testing.T, c *currentScopedCollection, want bool) {
	t.Helper()
	result, ticket := c.prepare(t)
	health := ticket.Health()
	if (health.TransferCollectionPreference != nil) != want || health.Trial != nil || health.TransferComparison != nil || (result.Plan.ReasonCode == routing.RoutePlanReasonTransferCollection) != want {
		t.Fatalf("initial preference want %v, got %s, misses %+v", want, result.Plan.ReasonCode, c.entry().collectionDemand)
	}
}

func TestInitialCollectionGivesWayToShortExchanges(t *testing.T) {
	for _, direct := range []bool{true, false} {
		t.Run(fmt.Sprintf("direct-original-%t", direct), func(t *testing.T) {
			c := newCurrentScopedCollection(t, direct)
			c.stream(t, "first-alternate", 1, nil, 128<<10)
			initial := c.entry().transfer.Decision
			requireInitialCollection(t, c, true)
			for i := range defaultTransferSamplesPerPath {
				collectionTestFinish(t, c, collectionTestStream(t, c, fmt.Sprintf("brief-%d", i)), 8192, false)
				requireInitialCollection(t, c, i+1 < defaultTransferSamplesPerPath)
			}
			// A short exchange is not a throughput sample or a new trial budget.
			if item := c.entry().transfer.Decision; len(item.Samples) != 1 || item.ValidUntilUnixMS != initial.ValidUntilUnixMS || item.Baseline != nil || item.Trial != nil {
				t.Fatal("ordinary replies changed transfer history")
			}
			c.newDNS(t, c.f.query.DNSContextID)
			c.stream(t, "qualified-original", 0, nil, 128<<10)
			requireInitialCollection(t, c, true)
			if c.entry().collectionDemand.rounds != 0 {
				t.Fatal("new measurement inherited misses")
			}
			c.stream(t, "qualified-original-2", 0, nil, 128<<10)
			c.stream(t, "qualified-original-3", 0, nil, 128<<10)
			c.newDNS(t, c.f.query.DNSContextID)
			_, ticket := c.prepare(t)
			if trial := ticket.Health().Trial; trial == nil || trial.Metadata().MaxNewConnections != 3 || trial.Metadata().MaxConcurrentConnections != 1 {
				t.Fatal("new downloads lost their bounded trial")
			}
		})
	}
}

func TestInitialCollectionRequiresIndependentClosedReplies(t *testing.T) {
	c := newCurrentScopedCollection(t, false)
	c.stream(t, "first", 1, nil, 128<<10)
	until := c.f.query.Target.DNSValidUntilUnixMS
	var opened []*RuntimeEnhancementTargetFlow
	for i := range 6 {
		opened = append(opened, collectionTestStream(t, c, fmt.Sprintf("parallel-%d", i)))
	}
	for _, f := range opened {
		collectionTestFinish(t, c, f, 1024, false)
	}
	if n := c.entry().collectionDemand.rounds; n != 1 {
		t.Fatalf("one concurrent burst counted %d times", n)
	}
	collectionTestFinish(t, c, collectionTestStream(t, c, "silent"), 0, false)
	collectionTestFinish(t, c, collectionTestStream(t, c, "failed"), 1024, true)
	collectionTestFinish(t, c, collectionTestStream(t, c, "full"), defaultTransferMinBytes, false)
	if n := c.entry().collectionDemand.rounds; n != 1 {
		t.Fatalf("short responses misclassified: %d", n)
	}
	requireInitialCollection(t, c, true)
	for _, id := range []string{"second", "third"} {
		collectionTestFinish(t, c, collectionTestStream(t, c, id), 1024, false)
	}
	requireInitialCollection(t, c, false)
	if m := c.entry().collectionDemand; m.untilMS > until || m.full(until) {
		t.Fatal("short observations renewed their DNS lifetime")
	}
	c.f.clock.Store(until + time.Second.Milliseconds())
	c.newDNS(t, c.f.query.DNSContextID)
	requireInitialCollection(t, c, true)
}

func TestInitialCollectionYieldsAfterIdleButKeepsSamplesAndBudget(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprintf("direct-original-%t", direct), func(t *testing.T) {
			c := newCurrentScopedCollection(t, direct)
			f := c.stream(t, "download", 0, nil, 128<<10)
			initial := cloneScopedTransferState(c.entry().transfer)
			first := c.entry().collectionDemand.lastBulkNS
			// More progress on the same stream is new demand, not a new sample.
			scopedTransferWindow(t, c.f.learner, f, c.f.clock, 4, time.Second, 128<<10)
			last := c.entry().collectionDemand.lastBulkNS
			if last <= first || !reflect.DeepEqual(initial, c.entry().transfer) {
				t.Fatal("lost progress or duplicated a sample")
			}
			at := last/1_000_000 + responseComparisonTTLMS
			c.f.clock.Store(at - 1)
			c.newDNS(t, c.f.query.DNSContextID)
			c.recapture(t)
			requireInitialCollection(t, c, true)
			c.f.clock.Store(at)
			requireInitialCollection(t, c, false)
			// Aging the preference cannot retire the original cohort or
			// manufacture an authorization, measurement or extra trial.
			if e := c.entry(); !reflect.DeepEqual(initial, e.transfer) || e.shortOffer != nil || e.trial != nil {
				t.Fatal("idle projection changed the ledger")
			}
			c.stream(t, "resume", 0, nil, 128<<10)
			requireInitialCollection(t, c, true)
			c.stream(t, "complete", 0, nil, 128<<10)
			c.newDNS(t, c.f.query.DNSContextID)
			_, ticket := c.prepare(t)
			trial := ticket.Health().Trial
			if trial == nil || trial.Metadata().MaxNewConnections != 3 || c.entry().transfer.Decision.ValidUntilUnixMS != initial.Decision.ValidUntilUnixMS {
				t.Fatal("resume did not use the same finite cohort")
			}
			e := c.entry()
			if e.shortCollectionDeadline(at+responseComparisonTTLMS+10000) != 0 {
				t.Fatal("an actual trial yielded to a short offer")
			}
		})
	}
}

func TestInitialCollectionProgressAcrossOverlappingBursts(t *testing.T) {
	c := newCurrentScopedCollection(t, false)
	c.stream(t, "first", 0, nil, 128<<10)
	// A single continuously busy target can have three non-overlapping
	// completions. The later half of one burst overlaps the next burst.
	a := collectionTestStream(t, c, "a")
	b := collectionTestStream(t, c, "b")
	collectionTestFinish(t, c, a, 3000, false)
	d := collectionTestStream(t, c, "c")
	collectionTestFinish(t, c, b, 3000, false)
	e := collectionTestStream(t, c, "d")
	collectionTestFinish(t, c, d, 3000, false)
	f := collectionTestStream(t, c, "e")
	collectionTestFinish(t, c, e, 3000, false)
	requireInitialCollection(t, c, true)
	collectionTestFinish(t, c, f, 3000, false)
	requireInitialCollection(t, c, false)
	entry := c.entry()
	live := c.f.clock.Load()
	if entry.shortCollectionDeadline(live) != c.f.query.Target.DNSValidUntilUnixMS {
		t.Fatal("lost original trigger lifetime")
	}
	entry.shortOffer = &runtimeShortExplorationOffer{issued: live, until: live + 100}
	entry.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: live, Reserved: []uint16{0, 1}}
	entry.observeCollectionDemand(entry.transfer.Decision.Samples[0])
	if entry.shortOffer == nil || !entry.collectionDemand.full(live) {
		t.Fatal("duplicate historical measurement displaced newer work")
	}
	changed := entry.transfer.Decision.Samples[0]
	changed.ObservedUnixNS = (live + 1) * 1_000_000
	entry.observeCollectionDemand(changed)
	if entry.shortOffer != nil || entry.collectionDemand.full(live+1) || entry.shortBudget.Reserved[1] != 1 {
		t.Fatal("new download retained an offer or refunded its debit")
	}
}

func TestInitialCollectionRejectedCloseCannotAdvance(t *testing.T) {
	for _, settled := range []bool{true, false} {
		t.Run(fmt.Sprintf("prior-download-settled-%t", settled), func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			c := newCurrentScopedCollectionWithStore(t, store, false)
			t.Cleanup(func() { _ = c.f.svc.Close() })
			first := c.stream(t, "first", 0, nil, 128<<10)
			if settled {
				x := scopedTransferNextFacts(first, c.f.clock, 4, 20*time.Millisecond, 1024)
				x.Kind, x.Windows[0].Terminal = "transport_closed", true
				scopedTransferSettleOriginalTerminalForTest(t, c.f.learner, first, &enhancementLearningTestWitness{lease: first.private.lease, current: true, facts: x})
			}
			f := collectionTestStream(t, c, "cancelled")
			w := collectionTestClose(c, f, 4096, false)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			store.coreState.gcClock = func() time.Time { cancel(); return time.Now() }
			r, err := c.f.learner.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{w})
			store.coreState.gcClock = nil
			if err == nil || r.Accepted != 0 || f.TerminalSettled() || c.entry().collectionDemand.rounds != 0 {
				t.Fatal("unacknowledged receipt changed preference")
			}
			scopedTransferSettleOriginalTerminalForTest(t, c.f.learner, f, w)
			// A withdrawn, still-unfinished download cannot be authenticated by
			// retrying a different short socket. Only its sealed predecessor survives.
			entry := c.entry()
			var want uint8
			if settled {
				want = 1
			}
			if !f.TerminalSettled() || entry.transferAuthenticated != settled || entry.collectionDemand.rounds != want {
				t.Fatalf("retry settled=%v transfer authenticated=%v prior sealed=%v rounds=%d", f.TerminalSettled(), entry.transferAuthenticated, settled, entry.collectionDemand.rounds)
			}
		})
	}
}

func TestInitialCollectionUsesQualifiedActualDownloadAcrossDirections(t *testing.T) {
	direct := routing.BoundPathRef{Type: routing.PathTypeDirect}
	proxy := routing.BoundPathRef{Type: routing.PathTypeProxyGroup, Name: "group"}
	other := routing.BoundPathRef{Type: routing.PathTypeNode, Name: "other"}
	for _, pair := range [][2]routing.BoundPathRef{{proxy, direct}, {direct, proxy}, {direct, other}} {
		original, actual := pair[0], pair[1]
		first := runtimeTransferSample{Path: actual, StartedUnixNS: 1_000_000_000, ObservedUnixNS: 4_000_000_000,
			ElapsedNS: defaultTransferMinElapsedNS, Windows: defaultTransferMinWindows, DownloadBytes: closedBulkMinBytes}
		d := runtimeTransferDecision{Binding: routing.RouteObservedBinding{OriginalPath: original}, CreatedUnixMS: 4000, Samples: []runtimeTransferSample{first}}
		if got := scopedInitialBaseline(&d); got != actual || d.Binding.OriginalPath != original || d.Trial != nil || d.Baseline != nil {
			t.Fatal("changed grant or failed to retain a real download")
		}
		for _, mutate := range []func(*runtimeTransferSample){
			func(x *runtimeTransferSample) { x.DownloadBytes-- },
			func(x *runtimeTransferSample) { x.ElapsedNS-- },
			func(x *runtimeTransferSample) { x.Windows-- },
			func(x *runtimeTransferSample) { x.TrialIdentitySHA256 = "earlier" },
			func(x *runtimeTransferSample) { x.StartedUnixNS = 0 },
			func(x *runtimeTransferSample) { x.Path = routing.BoundPathRef{} },
			func(x *runtimeTransferSample) { x.Path = original },
		} {
			x := first
			mutate(&x)
			d.Samples = []runtimeTransferSample{x, first}
			if got := scopedInitialBaseline(&d); got != original {
				t.Fatal("ineligible or later stream moved the baseline", x)
			}
		}
	}
	d := runtimeTransferDecision{Binding: routing.RouteObservedBinding{OriginalPath: proxy}, Samples: []runtimeTransferSample{
		{Path: other, StartedUnixNS: 1, ObservedUnixNS: 3_000_000_001, ElapsedNS: defaultTransferMinElapsedNS, Windows: defaultTransferMinWindows, DownloadBytes: closedBulkMinBytes},
	}}
	if scopedInitialBaseline(&d) != proxy {
		t.Fatal("a sibling skipped the original before testing the other direction")
	}
}

func TestInitialCollectionTestsOnlyEligibleOriginalFirst(t *testing.T) {
	base := routing.BoundPathRef{Type: routing.PathTypeDirect}
	original := routing.BoundPathRef{Type: routing.PathTypeNode, Name: "start"}
	other := routing.BoundPathRef{Type: routing.PathTypeNode, Name: "peer"}
	d := runtimeTransferDecision{Binding: routing.RouteObservedBinding{OriginalPath: original}}
	eligible := []routing.BoundPathRef{base, other, original}
	frozen := append([]routing.BoundPathRef(nil), eligible...)
	got := scopedInitialChallengers(&d, base, eligible)
	if !reflect.DeepEqual(got, []routing.BoundPathRef{original, base, other}) || !reflect.DeepEqual(eligible, frozen) {
		t.Fatal("changed rank result or compared a different member first")
	}
	if !reflect.DeepEqual(scopedInitialChallengers(&d, base, eligible[:2]), eligible[:2]) {
		t.Fatal("introduced an unavailable original")
	}
	for _, mode := range []string{"sealed", "trial", "relearning", "ordinary"} {
		next, x := d, base
		switch mode {
		case "sealed":
			next.Baseline = &base
		case "trial":
			next.Trial = &routing.RouteTransferTrial{}
		case "relearning":
			next.RelearnAfterUnixMS = 52
		case "ordinary":
			x = original
		}
		if !reflect.DeepEqual(scopedInitialChallengers(&next, x, eligible), frozen) {
			t.Fatal("overrode the established choice", mode)
		}
	}
}
