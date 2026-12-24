package appservice

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Exercise the real SQLite writer with frozen observations. Each batch owns
// distinct target keys. Only the publisher updates an unrelated sentinel.
// Sampling counters by delta keeps earlier tests and production atomics intact.
func TestOpeningShadowPressure(t *testing.T) {
	for _, n := range []int{1, 16, 64, 256} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			t.Run("unrelated", func(t *testing.T) { runOpeningPressure(t, n, 1) })
			t.Run("contended", func(t *testing.T) { runOpeningPressure(t, n, 4) })
		})
	}
}

func runOpeningPressure(t *testing.T, targets, workers int) {
	t.Helper()
	f := newSpeedTestFixture(t, t.TempDir())
	defer func() {
		if err := f.svc.Close(); err != nil {
			t.Error(err)
		}
	}()
	p, s := f.learner.private, f.svc.stateStore()
	db := p.core.history.db
	original, err := readCoreStateMetadata(db)
	if err != nil {
		t.Fatal(err)
	}
	now := f.clock.Add(200)
	other, ok := p.key(f.lease, f.query, now)
	if !ok {
		t.Fatal("no sentinel key")
	}
	view := p.cache.view.Load().successor(now)
	updates := make([]openingUpdate, targets)
	for i := range updates {
		q := f.query
		q.Target.Identity.Value = fmt.Sprintf("download-%03d.customer.com", i)
		k, ok := p.key(f.lease, q, now)
		if !ok || k == other {
			t.Fatal("invalid pressure target", i)
		}
		view.entries[k] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, openingRevision: &openingRevision{}}
		r := openingForTest(openingLookup(k, q, now).exact, now-100)
		r.profile, r.grant, r.target = k.Scope.ProfileID, k.Scope.RecordSHA256, speedPriorTargetHash(k.Target)
		r.winner = q.Candidates[1].SemanticSHA256
		if !r.valid() {
			t.Fatal("invalid pressure row", i)
		}
		updates[i] = openingUpdate{key: k, row: r}
	}
	p.cache.view.Store(view)
	publish := func() {
		view = view.successor(f.clock.Add(1))
		view.entries[other] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, lastUsed: view.observedAt, openingRevision: &openingRevision{}}
		p.cache.view.Store(view)
	}

	// Every submission sees a new view before entering the writer. In a
	// contended wave also publish while the independent batches are released.
	const batchSize = 4
	batches := slices.Collect(slices.Chunk(updates, batchSize))
	initial := openingPressureCounts()
	start := time.Now()
	for wave := range slices.Chunk(batches, workers) {
		live, before := view, p.core.interactions.Load()
		publish()
		if workers == 1 {
			p.writeOpenings(live, before, wave[0])
			continue
		}
		gate := make(chan struct{})
		var ready, done sync.WaitGroup
		ready.Add(len(wave))
		for _, batch := range wave {
			done.Go(func() {
				ready.Done()
				<-gate
				p.writeOpenings(live, before, batch)
			})
		}
		ready.Wait()
		close(gate)
		publish()
		done.Wait()
	}
	elapsed := time.Since(start)
	delta := openingPressureCounts()
	for key, value := range initial {
		delta[key] -= value
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	got, err := loadInteractionView(tx)
	if err != nil {
		t.Fatal(err)
	}
	after, err := readCoreStateMetadata(tx)
	if err != nil {
		t.Fatal(err)
	}
	history, err := readRuntimeHistoryMetadata(tx)
	if err != nil {
		t.Fatal(err)
	}
	mode := "unrelated"
	if workers > 1 {
		mode = "contended"
	}
	var report strings.Builder
	for _, key := range slices.Sorted(maps.Keys(delta)) {
		fmt.Fprintf(&report, " %s=%d", key, delta[key])
	}
	t.Logf("OPENING_SHADOW_PRESSURE targets=%d mode=%s batch=%d workers=%d%s db_rows=%d elapsed_us=%d",
		targets, mode, min(batchSize, targets), min(workers, len(batches)), report.String(), len(got.openings), elapsed.Microseconds())
	if after != original || history.version != original.version || s.version != original.version || p.cache.view.Load() != view {
		t.Fatal("shadow publication changed the production version or learning view")
	}
	published := p.core.interactions.Load()
	if len(got.exact) != 0 || len(published.exact) != 0 || !maps.EqualFunc(got.openings, published.openings, func(a, b *openingPrior) bool { return *a == *b }) {
		t.Fatal("SQLite and published shadow index diverged or produced a rankable interaction")
	}
	var committed, rows int64
	for _, batch := range batches {
		count := 0
		for _, u := range batch {
			if r := got.openings[u.row.key]; r != nil {
				if r.target != u.row.target || r.winner != u.row.winner || r.observed != now {
					t.Fatal("stored evidence does not match the submitted target", u.key.Target.Value)
				}
				count++
			}
		}
		if count != 0 {
			if count != len(batch) {
				t.Fatal("partially committed shadow batch")
			}
			committed++
			rows += int64(count)
		}
	}
	if delta["view_changed"] != 0 || delta["stale"] != 0 || delta["failed"] != 0 || delta["noop"] != 0 {
		t.Fatal("disjoint targets or unrelated publications rejected valid writes")
	}
	if delta["le_1ms"]+delta["gt_1_le_5ms"]+delta["gt_5_le_20ms"]+delta["gt_20ms"] != delta["attempts"] {
		t.Fatal("latency buckets do not cover each completed attempt once")
	}
	if delta["attempts"] != int64(len(batches)) || delta["attempts"] != committed+delta["busy"] ||
		delta["busy"] != delta["worker_busy"]+delta["connection_busy"]+delta["state_busy"]+delta["budget"] ||
		delta["committed"] != committed || delta["rows"] != int64(targets) || rows != int64(len(got.openings)) || rows+delta["dropped_rows"] != delta["rows"] {
		t.Fatal("write outcomes do not account for all submitted batches and rows")
	}
}

func openingPressureCounts() map[string]int64 {
	return map[string]int64{
		"attempts": shadowCounts.writeAttempts.Load(), "committed": shadowCounts.writeCommitted.Load(), "noop": shadowCounts.writeNoop.Load(),
		"busy": shadowCounts.writeBusy.Load(), "worker_busy": shadowCounts.writeWorkerBusy.Load(), "connection_busy": shadowCounts.writeConnectionBusy.Load(),
		"state_busy": shadowCounts.writeStateBusy.Load(), "budget": shadowCounts.writeBudget.Load(), "failed": shadowCounts.writeFailed.Load(),
		"stale": shadowCounts.writeStale.Load(), "view_changed": shadowCounts.writeViewChanged.Load(), "base_changed": shadowCounts.writeBaseChanged.Load(),
		"ineligible": shadowCounts.writeIneligible.Load(), "rows": shadowCounts.writeRows.Load(), "dropped_rows": shadowCounts.writeDroppedRows.Load(),
		"write_us": shadowCounts.writeMicros.Load(), "le_1ms": shadowCounts.writeWithinOne.Load(), "gt_1_le_5ms": shadowCounts.writeWithinFive.Load(),
		"gt_5_le_20ms": shadowCounts.writeWithinTwenty.Load(), "gt_20ms": shadowCounts.writeOverTwenty.Load(),
	}
}
