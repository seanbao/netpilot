package appservice

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestConcurrentTransferSpeedPriorAndRank(t *testing.T) {
	for _, tc := range []struct {
		trialMiB int64
		winner   int
	}{
		{18, 0}, // faster than any single stream, slower than the shared burst
		{75, 1}, // still decisively faster than the entire burst
	} {
		t.Run(fmt.Sprintf("candidate-%d", tc.trialMiB), func(t *testing.T) {
			f := newSpeedTestFixture(t, t.TempDir())
			defer f.svc.Close()
			var flows [3]*RuntimeEnhancementTargetFlow
			for i := range flows {
				flows[i] = openSpeedTestStream(t, &f, 0, fmt.Sprintf("base-%d", i), nil)
			}
			for seq := int64(1); seq <= 3; seq++ {
				for _, flow := range flows {
					scopedTransferWindow(t, f.learner, flow, f.clock, seq, time.Second, 10<<20)
				}
			}
			h, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
			if !ok || h.Trial == nil || h.Trial.Metadata().MaxConcurrentConnections != 1 {
				t.Fatal("missing single-stream trial")
			}
			for i := 0; i < 3; i++ {
				flow := openSpeedTestStream(t, &f, 1, fmt.Sprintf("trial-%d", i), h.Trial)
				for seq := int64(1); seq <= 3; seq++ {
					scopedTransferWindow(t, f.learner, flow, f.clock, seq, time.Second, tc.trialMiB<<20)
				}
			}
			h, ok = f.learner.Read(f.lease, f.query, f.clock.Load())
			c := h.TransferComparison
			// Three streams opened 10 ms apart, 90 MiB in 3020 ms.
			if !ok || c == nil || c.BaselineUpperBPS != (90<<20)*1000/3020 || c.BaselineLowerBPS != 10<<20 || c.TypicalRatesUntilUnixMS != 0 {
				t.Fatalf("unexpected comparison %+v", c)
			}
			result, _ := f.prepare(t)
			if result.OrderedCandidateIdentities[0] != f.query.Candidates[tc.winner].Identity ||
				(result.Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer) != (tc.winner == 1) {
				t.Fatal("unexpected download choice", result.Plan.ReasonCode)
			}
			var count int
			if err := f.svc.stateStore().coreState.history.db.QueryRow("SELECT count(*) FROM core_speed_prior").Scan(&count); err != nil || count != 0 {
				t.Fatal("one burst became durable evidence", count, err)
			}
		})
	}
}

func TestConcurrentTransferCeiling(t *testing.T) {
	const sec = int64(time.Second)
	stream := func(start int64) runtimeTransferSample {
		return runtimeTransferSample{StartedUnixNS: start * sec, ObservedUnixNS: (start + 3) * sec, ElapsedNS: 3 * sec, DownloadBytes: 30 << 20}
	}
	for _, tc := range []struct {
		name    string
		starts  [3]int64
		want    uint64
		overlap bool
	}{
		{"touching", [3]int64{4, 1, 7}, 10 << 20, false},
		{"partial", [3]int64{3, 1, 10}, 12 << 20, true},
		{"pair plus later stream", [3]int64{4, 30, 4}, 20 << 20, true},
		{"three together", [3]int64{1, 1, 1}, 30 << 20, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			samples := []runtimeTransferSample{stream(tc.starts[0]), stream(tc.starts[1]), stream(tc.starts[2])}
			upper := uint64(10 << 20)
			if overlap := concurrentTransferCeiling(samples, &upper); overlap != tc.overlap || upper != tc.want {
				t.Fatal(overlap, upper)
			}
		})
	}
	s := stream(1)
	s.ObservedUnixNS = s.StartedUnixNS + sec
	if transferBatchRate(s, s) != 20<<20 {
		t.Fatal("short wall span inflated throughput")
	}
	s.DownloadBytes = math.MaxInt64
	if transferBatchRate(s, s, s) != routing.MaxHealthThroughputBPS {
		t.Fatal("overflow")
	}
}

func TestConcurrentTransferReviews(t *testing.T) {
	for _, row := range []uint32{0, 1} {
		t.Run(fmt.Sprintf("original-%d", row), func(t *testing.T) {
			c := &currentScopedReviewFixture{f: newDefaultScopedTransfer(t, nil, row, false)}
			burst := func(prefix string, path int, rate int64) {
				t.Helper()
				if c.f.clock.Load()+3100 >= c.f.lease.Binding().ValidUntilUnixMS {
					c.f.freshCapture(t)
				}
				var flows [3]*RuntimeEnhancementTargetFlow
				for i := range flows {
					flows[i] = c.f.open(t, fmt.Sprintf("%s-%d", prefix, i), path, nil)
				}
				for seq := int64(1); seq <= 3; seq++ {
					for _, flow := range flows {
						c.f.window(t, flow, seq, rate)
					}
				}
			}
			serial := func(prefix string, path int, trial *RuntimeEnhancementTransferTrial, rate int64) {
				t.Helper()
				for i := range 3 {
					c.stream(t, fmt.Sprintf("%s-%d", prefix, i), path, trial, rate, false, false)
				}
			}
			check := func(want int, phase string) {
				t.Helper()
				h := c.f.health(t)
				r := c.f.rank(t, h)
				if r.OrderedCandidateIdentities[0] != c.f.query.Candidates[want].Identity {
					t.Fatalf("%s: got %v reason %s want %d", phase, r.OrderedCandidateIdentities, r.Plan.ReasonCode, want)
				}
				if err := validateScopedTransferState(defaultScopedTransferStoredEntry(t, c.f)); err != nil {
					t.Fatal(phase, err)
				}
			}
			burst("original", 0, 10<<20)
			trial := c.f.health(t).Trial
			if trial == nil {
				t.Fatal("missing trial")
			}
			serial("trial", 1, trial, 18<<20)
			check(0, "aggregate beats single flow")
			burst("same-load", 0, 10<<20)
			check(0, "same aggregate")
			serial("slow", 0, nil, 2<<20)
			check(1, "genuine slowdown")
			burst("still-fast", 1, 1<<20)
			check(1, "three shared streams still beat two MiB/s")
			serial("slow-again", 1, nil, 256<<10)
			check(0, "repeated reversal")
		})
	}
}

func TestConcurrentTransferPreservesFasterTrialOnReview(t *testing.T) {
	c := newCurrentScopedReviewFixture(t, nil, 0)
	before := c.decision(t)
	var flows [3]*RuntimeEnhancementTargetFlow
	for i := range flows {
		flows[i] = c.f.open(t, fmt.Sprintf("shard-%d", i), 1, nil)
	}
	for seq := int64(1); seq <= 3; seq++ {
		for _, flow := range flows {
			c.f.window(t, flow, seq, currentScopedReviewOriginalRate*2/3)
		}
	}
	after := c.decision(t)
	if after.RetiredAtUnixMS != 0 || after.ValidUntilUnixMS != before.ValidUntilUnixMS || c.f.rank(t, c.f.health(t)).OrderedCandidateIdentities[0] != c.f.query.Candidates[1].Identity {
		t.Fatal("parallel split withdrew measured winner or renewed its deadline")
	}
	if err := validateScopedTransferState(defaultScopedTransferStoredEntry(t, c.f)); err != nil {
		t.Fatal(err)
	}
}
