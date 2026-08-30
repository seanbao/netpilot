package statistic

import (
	"encoding/json"
	"strings"
	"testing"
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
	flow := manager.trackTraffic([]string{"Edge", "Office", "Edge"}, true)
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
	manager.ResetNodeTraffic()
	flow.downloaded(100)
	next := manager.trackTraffic([]string{"Edge"}, true)
	next.downloaded(3)
	manager.trackTraffic([]string{"Edge"}, false).downloaded(110)
	got := manager.nodeTrafficSnapshot()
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

func testManager() *Manager {
	return &Manager{
		uploadTemp:    atomic.NewInt64(0),
		downloadTemp:  atomic.NewInt64(0),
		uploadBlip:    atomic.NewInt64(0),
		downloadBlip:  atomic.NewInt64(0),
		uploadTotal:   atomic.NewInt64(0),
		downloadTotal: atomic.NewInt64(0),
	}
}
