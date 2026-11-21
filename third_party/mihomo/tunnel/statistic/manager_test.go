package statistic

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	"github.com/metacubex/mihomo/common/utils"
)

func TestSnapshotWithRecentlyClosedRetainsThenExpiresShortLivedTracker(t *testing.T) {
	manager := testManager()
	now := time.Unix(1_700_000_000, 0)
	info := &TrackerInfo{
		UUID:          utils.NewUUIDV4(),
		UploadTotal:   atomic.NewInt64(7),
		DownloadTotal: atomic.NewInt64(11),
		Start:         now.Add(-time.Second),
	}
	manager.rememberClosed(info.UUID.String(), info, now)

	retained := manager.snapshotWithRecentlyClosed(5*time.Second, now.Add(4*time.Second))
	if len(retained.Connections) != 1 || retained.Connections[0] == info {
		t.Fatalf("recently closed snapshot = %#v, want retained tracker", retained.Connections)
	}
	terminal := retained.Connections[0]
	if terminal.ClosedAt == nil || !terminal.ClosedAt.Equal(now) || terminal.UploadTotal.Load() != 7 ||
		terminal.DownloadTotal.Load() != 11 {
		t.Fatalf("recently closed terminal = %#v, want frozen counters and closure", terminal)
	}
	info.UploadTotal.Store(99)
	if terminal.UploadTotal.Load() != 7 {
		t.Fatalf("recently closed upload = %d, want immutable terminal 7", terminal.UploadTotal.Load())
	}

	expired := manager.snapshotWithRecentlyClosed(5*time.Second, now.Add(6*time.Second))
	if len(expired.Connections) != 0 {
		t.Fatalf("expired recently closed snapshot = %#v, want empty", expired.Connections)
	}
}

func TestNodeTrafficSurvivesConnectionExpirationAndExcludesPreviousSession(t *testing.T) {
	manager := testManager()
	flow := manager.trackTraffic([]string{"Edge", "Office", "Edge"}, true, 0)
	flow.uploaded(7)
	flow.downloaded(11)
	now := time.Unix(1_700_000_000, 0)
	info := &TrackerInfo{
		UUID: utils.NewUUIDV4(), Start: now,
		UploadTotal: atomic.NewInt64(7), DownloadTotal: atomic.NewInt64(11),
	}
	manager.rememberClosed(info.UUID.String(), info, now)
	expired := manager.snapshotWithRecentlyClosed(time.Second, now.Add(2*time.Second))
	if len(expired.Connections) != 0 ||
		expired.NodeTraffic["Edge"] != (NodeTraffic{Upload: 7, Download: 11}) ||
		expired.NodeTraffic["Office"] != (NodeTraffic{Upload: 7, Download: 11}) {
		t.Fatalf("node totals after connection expired: %#v", expired.NodeTraffic)
	}
	if got := manager.SessionTraffic(); got != (NodeTraffic{Upload: 7, Download: 11}) {
		t.Fatalf("multi-hop transfer counted more than once: %#v", got)
	}
	manager.ResetNodeTraffic()
	flow.downloaded(100)
	if got := manager.SessionTraffic(); got != (NodeTraffic{}) {
		t.Fatalf("retired tracker credited next session: %#v", got)
	}
	next := manager.trackTraffic([]string{"Edge"}, true, manager.monitor.epoch.Load())
	next.downloaded(3)
	manager.trackTraffic([]string{"Edge"}, false, manager.monitor.epoch.Load()).downloaded(110)
	got := manager.nodeTrafficSnapshot()
	if total := manager.SessionTraffic(); total != (NodeTraffic{Download: 3}) {
		t.Fatalf("session total = %#v", total)
	}
	if len(got) != 1 || got["Edge"] != (NodeTraffic{Download: 3}) {
		t.Fatalf("node totals for the next runtime: %#v", got)
	}
}

func TestResetRecentlyClosedFencesTheNextEmbeddedRuntime(t *testing.T) {
	manager := testManager()
	now := time.Unix(1_700_000_000, 0)
	info := &TrackerInfo{
		UUID:          utils.NewUUIDV4(),
		UploadTotal:   atomic.NewInt64(0),
		DownloadTotal: atomic.NewInt64(0),
		Start:         now,
	}
	manager.rememberClosed(info.UUID.String(), info, now)

	manager.ResetRecentlyClosed()

	if got := manager.snapshotWithRecentlyClosed(5*time.Second, now); len(got.Connections) != 0 {
		t.Fatalf("reset recently closed snapshot = %#v, want empty", got.Connections)
	}
}

func TestSnapshotJSONDistinguishesActiveAndRecentlyClosedTrackers(t *testing.T) {
	manager := testManager()
	now := time.Unix(1_700_000_000, 0)
	active := &TrackerInfo{
		UUID:          utils.NewUUIDV4(),
		UploadTotal:   atomic.NewInt64(3),
		DownloadTotal: atomic.NewInt64(4),
		Start:         now.Add(-time.Second),
	}

	activeJSON, err := json.Marshal(&Snapshot{Connections: []*TrackerInfo{active}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(activeJSON), "closedAt") {
		t.Fatalf("active snapshot unexpectedly contains closedAt: %s", activeJSON)
	}

	manager.rememberClosed(active.UUID.String(), active, now)
	closedJSON, err := json.Marshal(manager.snapshotWithRecentlyClosed(5*time.Second, now))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(closedJSON), `"closedAt":"`) {
		t.Fatalf("closed snapshot omitted closedAt: %s", closedJSON)
	}
}

func TestManagerTickerWakesAndPauses(t *testing.T) {
	withManagerTestClock(t, func(t *testing.T) {
		manager := &Manager{}
		var starts, stops atomic.Int64
		stop := runManagerHandler(manager, func() (<-chan time.Time, func()) {
			starts.Add(1)
			ticks, stopTicker := newManagerTicker()
			return ticks, func() {
				stopTicker()
				stops.Add(1)
			}
		})
		defer stop()

		advance := func(duration time.Duration) {
			time.Sleep(duration)
			synctest.Wait()
		}
		checkTicker := func(wantStarts, wantStops int) {
			t.Helper()
			gotStarts, gotStops := int(starts.Load()), int(stops.Load())
			if gotStarts != wantStarts || gotStops != wantStops {
				t.Fatalf("ticker started %d times and stopped %d times, want %d starts and %d stops",
					gotStarts, gotStops, wantStarts, wantStops)
			}
		}
		checkRates := func(wantUp, wantDown int64) {
			t.Helper()
			if up, down := manager.Now(); up != wantUp || down != wantDown {
				t.Fatalf("Now() = (%d, %d), want (%d, %d)", up, down, wantUp, wantDown)
			}
		}

		advance(3 * time.Second)
		checkTicker(0, 0)
		tracker := managerTestTracker(1, time.Now())
		manager.Join(tracker)
		synctest.Wait()
		checkTicker(1, 0)
		advance(time.Second)
		checkTicker(1, 0)

		advance(time.Second / 2)
		manager.PushUploaded(17)
		manager.PushDownloaded(23)
		advance(time.Second/2 - time.Nanosecond)
		checkRates(0, 0)
		advance(time.Nanosecond)
		checkRates(17, 23)
		advance(time.Second)
		checkRates(0, 0)
		checkTicker(1, 0)

		manager.Leave(tracker)
		advance(recentlyClosedMaximumRetention)
		if got := manager.recentlyClosedLen(); got != 1 {
			t.Fatalf("records at the retention boundary = %d, want 1", got)
		}
		checkTicker(1, 0)
		advance(time.Second)
		if got := manager.recentlyClosedLen(); got != 0 {
			t.Fatalf("records after expiry = %d, want 0", got)
		}
		checkTicker(1, 1)
		advance(3 * time.Second)
		checkTicker(1, 1)

		for i, traffic := range []struct {
			push             func(int64)
			upload, download int64
		}{
			{manager.PushUploaded, 7, 0},
			{manager.PushDownloaded, 0, 11},
		} {
			traffic.push(traffic.upload + traffic.download)
			synctest.Wait()
			checkTicker(i+2, i+1)
			advance(time.Second)
			checkRates(traffic.upload, traffic.download)
			advance(time.Second)
			checkRates(0, 0)
			checkTicker(i+2, i+2)
		}

		now := time.Now()
		manager.RememberClosedInfo(managerTestTracker(2, now).Info(), now)
		synctest.Wait()
		checkTicker(4, 3)
		advance(recentlyClosedMaximumRetention + time.Second)
		checkTicker(4, 4)
		if got := manager.recentlyClosedLen(); got != 0 {
			t.Fatalf("standalone terminal records after expiry = %d, want 0", got)
		}
	})
}

func TestManagerConcurrentTrafficAndSnapshots(t *testing.T) {
	manager := testManager()
	stop := runManagerHandler(manager, func() (<-chan time.Time, func()) {
		ticker := time.NewTicker(time.Millisecond)
		return ticker.C, ticker.Stop
	})
	defer stop()

	const workers, iterations = 8, 128
	start := make(chan struct{})
	finished := make(chan struct{})
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		<-start
		var cursor string
		for {
			manager.Snapshot()
			manager.SnapshotWithRecentlyClosed(5 * time.Second)
			manager.Now()
			if update := manager.SnapshotConnectionMonitor(cursor); update != nil {
				cursor = update.Cursor
			}
			select {
			case <-finished:
				return
			default:
			}
		}
	}()

	var writers sync.WaitGroup
	writers.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer writers.Done()
			<-start
			for i := 0; i < iterations; i++ {
				tracker := managerTestTracker(uint64(worker*iterations+i+1), time.Now())
				manager.Join(tracker)
				manager.PushUploaded(3)
				tracker.UploadTotal.Add(3)
				manager.PushDownloaded(7)
				tracker.DownloadTotal.Add(7)
				manager.Leave(tracker)
			}
		}(worker)
	}
	close(start)
	writers.Wait()
	close(finished)
	<-readerDone

	if up, down := manager.Total(); up != workers*iterations*3 || down != workers*iterations*7 {
		t.Fatalf("Total() = (%d, %d), want (%d, %d)", up, down, workers*iterations*3, workers*iterations*7)
	}
	if got := len(manager.Snapshot().Connections); got != 0 {
		t.Fatalf("active records after all writers left = %d, want 0", got)
	}
}

func TestManagerRecentlyClosedEvictsOldestAtCapacity(t *testing.T) {
	withManagerTestClock(t, func(t *testing.T) {
		manager := testManager()
		now := time.Now()
		const overflow = 128
		// Equal close times use IDs to break ties, independent of insertion order.
		for i := recentlyClosedLimit + overflow; i > 0; i-- {
			leaveManagerTestTracker(manager, uint64(i), now)
		}
		snapshot := manager.snapshotWithRecentlyClosed(time.Second, now)
		if got := len(snapshot.Connections); got != recentlyClosedLimit {
			t.Fatalf("retained %d records, want %d", got, recentlyClosedLimit)
		}
		for _, info := range snapshot.Connections {
			if id := binary.BigEndian.Uint64(info.UUID[8:]); id <= overflow || id > recentlyClosedLimit+overflow {
				t.Fatalf("unexpected retained tracker ID %d", id)
			}
		}

		older := leaveManagerTestTracker(manager, recentlyClosedLimit+overflow+1, now.Add(-time.Second))
		if _, retained := manager.recentlyClosed.Load(older); retained {
			t.Fatal("out-of-order older close displaced a newer record")
		}
		tracker := managerTestTracker(overflow+2, now)
		manager.Join(tracker)
		if got := manager.recentlyClosedLen(); got != recentlyClosedLimit-1 {
			t.Fatalf("retained %d records after rejoin, want %d", got, recentlyClosedLimit-1)
		}
		manager.Leave(tracker)
		if got := manager.recentlyClosedLen(); got != recentlyClosedLimit {
			t.Fatalf("retained %d records after rejoined tracker left, want %d", got, recentlyClosedLimit)
		}
	})
}

func TestManagerRecentlyClosedPrunesExpiredBeforeCapacityEviction(t *testing.T) {
	withManagerTestClock(t, func(t *testing.T) {
		manager := testManager()
		now := time.Now()
		expired := now.Add(-recentlyClosedMaximumRetention - time.Nanosecond)
		for i := 0; i < recentlyClosedLimit/2; i++ {
			leaveManagerTestTracker(manager, uint64(2*i+1), now)
			leaveManagerTestTracker(manager, uint64(2*i+2), expired)
		}
		leaveManagerTestTracker(manager, recentlyClosedLimit+1, now)
		if got, want := manager.recentlyClosedLen(), recentlyClosedLimit/2+1; got != want {
			t.Fatalf("retained %d records after pruning on Leave, want %d", got, want)
		}
		manager.recentlyClosed.Range(func(_ string, closed *recentlyClosedTracker) bool {
			if !closed.closedAt.Equal(now) {
				t.Fatalf("retained expired close at %v", closed.closedAt)
			}
			return true
		})

		manager.pruneRecentlyClosed(now.Add(recentlyClosedMaximumRetention + time.Nanosecond))
		if got := manager.recentlyClosedLen(); got != 0 {
			t.Fatalf("retained %d records after all entries expired, want 0", got)
		}
	})
}

func BenchmarkManager(b *testing.B) {
	b.Run("ShortConnections", func(b *testing.B) {
		manager := testManager()
		b.ReportAllocs()
		for id := uint64(1); b.Loop(); id++ {
			tracker := managerTestTracker(id, time.Now())
			manager.Join(tracker)
			manager.PushUploaded(3)
			manager.PushDownloaded(7)
			manager.Leave(tracker)
		}
		b.ReportMetric(float64(manager.recentlyClosed.Size()), "retained-conns")
	})

	b.Run("IdleSnapshot", func(b *testing.B) {
		manager := testManager()
		b.ReportAllocs()
		for b.Loop() {
			manager.SnapshotWithRecentlyClosed(5 * time.Second)
		}
	})
}

func managerTestTracker(id uint64, start time.Time) *tcpTracker {
	info := &TrackerInfo{Start: start, transfer: newTransferSampler(start, 0, 0)}
	binary.BigEndian.PutUint64(info.UUID[8:], id)
	return &tcpTracker{TrackerInfo: info}
}

type retirementTestTracker struct {
	*tcpTracker
	close func() error
}

func (t *retirementTestTracker) Close() error { return t.close() }

func TestRetirementTracksOnlyUnsettledConnections(t *testing.T) {
	withManagerTestClock(t, func(t *testing.T) {
		manager := testManager()
		hold := make(chan struct{})
		finish := sync.OnceFunc(func() { close(hold) })
		defer finish()
		join := func(id uint64, wait <-chan struct{}) *retirementTestTracker {
			tracker := &retirementTestTracker{tcpTracker: managerTestTracker(id, time.Now())}
			tracker.close = func() error {
				if wait != nil {
					<-wait
				}
				manager.Leave(tracker)
				return nil
			}
			manager.Join(tracker)
			return tracker
		}
		join(1, hold)
		batch := manager.RetireActiveTrackers(nil)
		for i := uint64(2); i < 50; i++ {
			join(i, nil)
			if manager.RetireActiveTrackers(batch) != batch {
				t.Fatal("started another close batch while a tracker was blocked")
			}
			synctest.Wait()
			if len(batch.captured) != 1 {
				t.Fatalf("retained completed tracker IDs: %d", len(batch.captured))
			}
		}
		for id := uint64(50); id < 65; id++ {
			join(id, hold)
		}
		manager.RetireActiveTrackers(batch)
		synctest.Wait()
		queued := join(65, nil)
		manager.RetireActiveTrackers(batch)
		manager.Leave(queued)
		manager.RetireActiveTrackers(batch)
		synctest.Wait()
		if batch.workers != 16 || len(batch.queue) != 0 || batch.pending != 16 {
			t.Fatalf("workers=%d queued=%d pending=%d", batch.workers, len(batch.queue), batch.pending)
		}
		finish()
		<-batch.Done()
	})
}

func leaveManagerTestTracker(manager *Manager, id uint64, closedAt time.Time) string {
	tracker := managerTestTracker(id, closedAt.Add(-time.Millisecond))
	tracker.transfer.clock = func() time.Time { return closedAt }
	manager.Join(tracker)
	manager.Leave(tracker)
	return tracker.ID()
}

func runManagerHandler(manager *Manager, startTicker func() (<-chan time.Time, func())) func() {
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		manager.handle(stop, startTicker)
	}()
	return func() {
		close(stop)
		<-done
	}
}

func withManagerTestClock(t *testing.T, test func(*testing.T)) {
	t.Helper()
	// The standalone Mihomo module defaults to buffered timer channels.
	// synctest requires synchronous timer channels.
	t.Setenv("GODEBUG", os.Getenv("GODEBUG")+",asynctimerchan=0")
	synctest.Test(t, test)
}

func testManager() *Manager {
	return &Manager{}
}
