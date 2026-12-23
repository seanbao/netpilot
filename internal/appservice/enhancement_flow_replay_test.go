package appservice

import (
	"math"
	"math/rand"
	"strconv"
	"testing"
)

func replayFixtureFlow(i int, start, until int64) *RuntimeEnhancementTargetFlow {
	f := &runtimeScopedTransferFlow{positiveUntil: until}
	f.key.BindingOrdinal = uint32(i % 9)
	f.facts.AttemptID = strconv.Itoa(i / 3)
	f.facts.StartedUnixNS = start
	return &RuntimeEnhancementTargetFlow{private: f}
}

// The reference scans the entire set. Time order may differ from close
// order and DNS deadlines may expire before an earlier socket's deadline.
func TestFlowReplayMatchesOriginalWindow(t *testing.T) {
	type mark struct{ start, end int64 }
	cache := new(runtimeEnhancementTargetLearningStore)
	reference := make(map[runtimeScopedFlowReplayKey]mark)
	var floor int64
	rng := rand.New(rand.NewSource(38477))
	now := int64(1000)
	prune := func() {
		for k, v := range reference {
			if v.start <= floor || now >= v.end {
				delete(reference, k)
			}
		}
	}
	verify := func(i int) {
		t.Helper()
		if cache.flowAdmissionFloor != floor || len(cache.flowTombstones) != len(reference) || len(reference) > maxRuntimeTargetTransferStreams {
			t.Fatalf("operation %d: floor %d want %d, size %d want %d", i, cache.flowAdmissionFloor, floor, len(cache.flowTombstones), len(reference))
		}
		for _, order := range []*scopedReplayOrder{&cache.flowStarts, &cache.flowDeadlines} {
			if order.Len() != len(reference) {
				t.Fatalf("operation %d left an orphaned index entry", i)
			}
			for j, row := range order.rows {
				if cache.flowTombstones[row.key] != row || j > 0 && order.Less(j, (j-1)/2) ||
					cache.flowStarts.rows[row.startIndex] != row || cache.flowDeadlines.rows[row.deadlineIndex] != row {
					t.Fatalf("operation %d broke the replay index at %d", i, j)
				}
			}
		}
		for k, v := range reference {
			if got, ok := cache.flowTombstones[k]; !ok || got.StartedUnixNS != v.start || got.ValidUntilUnixMS != v.end {
				t.Fatalf("operation %d changed a retained replay fence", i)
			}
		}
	}
	for i := 0; i < 8192; i++ {
		if i%13 == 0 {
			now++
		}
		stamp := int64(500 + ((i + rng.Intn(200)) / 3))
		end := now + int64(rng.Intn(500))
		if i%93 == 0 {
			stamp = 100
		}
		if i%79 == 0 {
			end = now
		}
		flow := replayFixtureFlow(i, stamp, end)
		key := runtimeScopedFlowReplayKey{Key: flow.private.key, AttemptID: flow.private.facts.AttemptID}
		prune()
		if stamp > floor && now < end {
			reference[key] = mark{stamp, end}
		}
		if len(reference) > maxRuntimeTargetTransferStreams {
			oldest := int64(math.MaxInt64)
			for _, v := range reference {
				oldest = min(oldest, v.start)
			}
			floor = max(floor, oldest)
			prune()
		}
		retireDurableScopedTransferFlow(cache, flow, now)
		if !flow.private.retired.Load() {
			t.Fatal("durable flow still live")
		}
		if i%47 == 0 {
			verify(i)
		}
	}
	if floor == 0 {
		t.Fatal("did not exercise a full replay window")
	}
	verify(8192)
	now += 501
	prune()
	pruneScopedFlowTombstones(cache, now)
	verify(8193)
}

func TestFlowReplayOverflowRetiresTiesAndLeavesNoStaleHandles(t *testing.T) {
	cache := new(runtimeEnhancementTargetLearningStore)
	for i := 0; i < maxRuntimeTargetTransferStreams; i++ {
		retireDurableScopedTransferFlow(cache, replayFixtureFlow(i, 100, 500), 1)
	}
	retireDurableScopedTransferFlow(cache, replayFixtureFlow(1200, 99, 550), 1)
	if cache.flowAdmissionFloor != 99 || len(cache.flowTombstones) != maxRuntimeTargetTransferStreams {
		t.Fatal("an out-of-order close evicted newer records")
	}
	retireDurableScopedTransferFlow(cache, replayFixtureFlow(1201, 101, 420), 2)
	if cache.flowAdmissionFloor != 100 || len(cache.flowTombstones) != 1 {
		t.Fatal("equal start times were split at the admission floor")
	}
	pruneScopedFlowTombstones(cache, 420)
	for _, order := range []*scopedReplayOrder{&cache.flowStarts, &cache.flowDeadlines} {
		if order.Len() != 0 || len(cache.flowTombstones) != 0 {
			t.Fatal("deadline retained a stale record")
		}
		for _, row := range order.rows[:cap(order.rows)] {
			if row != nil {
				t.Fatal("expired replay entry kept reachable in a backing slice")
			}
		}
	}
}

func BenchmarkFlowReplayAtCapacity(b *testing.B) {
	// Reuse only value inputs, with the same synthetic identity coming
	// back after two full rotations of the ledger.
	cache := new(runtimeEnhancementTargetLearningStore)
	const n = 2 * maxRuntimeTargetTransferStreams
	flows := make([]*RuntimeEnhancementTargetFlow, n)
	for i := range flows {
		flows[i] = replayFixtureFlow(i, int64(i+1), 5000)
	}
	for _, flow := range flows[:n/2] {
		retireDurableScopedTransferFlow(cache, flow, 1)
	}
	i := n / 2
	b.ReportAllocs()
	for b.Loop() {
		f := flows[i%n]
		f.private.facts.StartedUnixNS = int64(i + 1)
		retireDurableScopedTransferFlow(cache, f, 1)
		i++
	}
	if len(cache.flowTombstones) != n/2 {
		b.Fatal("bad ledger size")
	}
}
