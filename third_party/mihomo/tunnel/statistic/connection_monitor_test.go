package statistic

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
)

func monitorTestTracker(m *Manager, start time.Time, metadata *C.Metadata) *tcpTracker {
	info := &TrackerInfo{
		UUID: utils.NewUUIDV4(), Start: start, Metadata: metadata, Chain: C.Chain{"edge", "group"},
		Rule: "DOMAIN", RulePayload: "monitor.example", monitorEpoch: m.monitor.epoch.Load(),
		transfer: newTransferSampler(start, 0, 0),
	}
	tracker := &tcpTracker{TrackerInfo: info, manager: m, traffic: m.trackTraffic(info.Chain, true, info.monitorEpoch)}
	m.Join(tracker)
	return tracker
}

func TestConnectionsMonitorDeltaHeartbeatTerminalAndCatchup(t *testing.T) {
	m := testManager()
	now := time.Now()
	flow := monitorTestTracker(m, now, &C.Metadata{Host: "monitor.example"})
	flow.transfer.clock = func() time.Time { return now }
	full := m.snapshotConnectionMonitor("", now)
	if !full.Full || len(full.Connections) != 1 || full.Connections[0].State != "new" ||
		full.NodeTraffic == nil || (*full.NodeTraffic)["edge"] != (NodeTraffic{}) {
		t.Fatalf("initial snapshot = %#v", full)
	}
	for i := 0; i < 9; i++ {
		now = now.Add(time.Second)
		if idle := m.snapshotConnectionMonitor(full.Cursor, now); idle != nil {
			t.Fatalf("idle poll copied rows or totals: %#v", idle)
		}
	}
	now = now.Add(time.Second)
	heartbeat := m.snapshotConnectionMonitor(full.Cursor, now)
	if heartbeat.Full || heartbeat.NodeTraffic != nil || heartbeat.Cursor == full.Cursor ||
		len(heartbeat.Connections) != 1 || heartbeat.Connections[0].State != "active" ||
		len(heartbeat.Connections[0].TransferWindows) != maxTransferWindows {
		t.Fatalf("heartbeat = %#v", heartbeat)
	}

	short := monitorTestTracker(m, now, &C.Metadata{Host: "short.example"})
	short.transfer.clock = func() time.Time { return now }
	now = now.Add(500 * time.Millisecond)
	short.UploadTotal.Add(4)
	short.traffic.uploaded(4)
	m.Leave(short)
	short.UploadTotal.Add(120) // A late writer cannot amend the terminal.
	closedAt := now
	flow.DownloadTotal.Add(17)
	flow.traffic.downloaded(17)
	now = now.Add(500 * time.Millisecond)
	delta := m.snapshotConnectionMonitor(heartbeat.Cursor, now)
	if delta.Full || len(delta.Connections) != 2 || delta.NodeTraffic == nil ||
		(*delta.NodeTraffic)["edge"] != (NodeTraffic{Upload: 4, Download: 17}) {
		t.Fatalf("byte/terminal delta = %#v", delta)
	}
	changed, closed := delta.Connections[0], delta.Connections[1]
	if changed.State != "active" || changed.DownloadTotal.Load() != 17 ||
		closed.State != "closed" || !closedAt.Equal(*closed.ClosedAt) ||
		closed.UploadTotal.Load() != 4 || len(closed.TransferWindows) != 1 || !closed.TransferWindows[0].Terminal {
		t.Fatalf("changed = %#v, terminal = %#v", changed, closed)
	}
	if idle := m.snapshotConnectionMonitor(delta.Cursor, now); idle != nil {
		t.Fatalf("terminal was delivered twice: %#v", idle)
	}
	for _, lost := range []string{heartbeat.Cursor, "", delta.Cursor} {
		catchup := m.snapshotConnectionMonitor(lost, now)
		if catchup.Epoch != full.Epoch || !catchup.Full || catchup.Cursor == lost ||
			len(catchup.Connections) != 2 || catchup.Connections[1].UploadTotal.Load() != 4 {
			t.Fatalf("catchup for %q: %#v", lost, catchup)
		}
	}
}

func TestConnectionsMonitorTrialWindowsRespectBindingAndAge(t *testing.T) {
	for _, test := range []struct {
		name, identity, attempt, owner string
		want                           []int
	}{
		{"trial", "sha256:" + strings.Repeat("a", 64), strings.Repeat("a", 32) + ":1", "rm1:" + strings.Repeat("b", 32) + ":1",
			[]int{1, 5, 9, 13, 17, 21, 25, 29, 33, 37, 41, 45, 49, 53, 57, 67, 77, 87}},
		{"invalid trial", "invalid", strings.Repeat("a", 32) + ":1", "rm1:" + strings.Repeat("b", 32) + ":1",
			[]int{1, 11, 21, 31, 41, 51, 61, 71, 81}},
		{"unbound", "sha256:" + strings.Repeat("a", 64), "", "",
			[]int{1, 11, 21, 31, 41, 51, 61, 71, 81}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := testManager()
			start := time.Now()
			now := start
			flow := monitorTestTracker(m, start, &C.Metadata{
				RouteTransferTrialIdentitySHA256: test.identity, RouteAttemptID: test.attempt, RouteAttemptOwnerEpoch: test.owner,
			})
			flow.transfer.clock = func() time.Time { return now }
			var emissions []int
			var cursor string
			lastSequence := int64(0)
			for i := 1; i <= 90; i++ {
				now = start.Add(time.Duration(i) * time.Second)
				if update := m.snapshotConnectionMonitor(cursor, now); update != nil {
					cursor = update.Cursor
					windows := update.Connections[0].TransferWindows
					if test.name == "trial" && i < 60 && windows[0].Sequence > lastSequence+1 {
						t.Fatalf("lost windows after %d: %+v", lastSequence, windows)
					}
					lastSequence = windows[len(windows)-1].Sequence
					emissions = append(emissions, int(lastSequence))
				}
			}
			if !reflect.DeepEqual(test.want, emissions) {
				t.Fatalf("window emissions = %v, want %v", emissions, test.want)
			}
		})
	}
}

func TestConnectionsMonitorResetRecoversKnownTerminalAfterRetention(t *testing.T) {
	m := testManager()
	now := time.Now()
	flow := monitorTestTracker(m, now, &C.Metadata{Host: "terminal.example"})
	flow.transfer.clock = func() time.Time { return now }
	m.snapshotConnectionMonitor("", now)
	now = now.Add(time.Second)
	flow.UploadTotal.Add(12)
	m.Leave(flow)
	closedAt := now
	flow.UploadTotal.Add(121)
	now = now.Add(recentlyClosedMaximumRetention + time.Second)
	m.pruneRecentlyClosed(now)

	catchup := m.snapshotConnectionMonitor("lost-cursor", now)
	if !catchup.Full || len(catchup.Connections) != 1 {
		t.Fatalf("catchup lost known terminal: %#v", catchup)
	}
	terminal := catchup.Connections[0]
	if terminal.State != "closed" || terminal.UploadTotal.Load() != 12 ||
		terminal.ClosedAt == nil || !terminal.ClosedAt.Equal(closedAt) ||
		len(terminal.TransferWindows) != 1 || !terminal.TransferWindows[0].Terminal {
		t.Fatalf("catchup lost exact terminal: %#v", terminal)
	}
}

func TestResetRecentlyClosedDoesNotSynthesizePriorSessionClosures(t *testing.T) {
	m := testManager()
	now := time.Now()
	flow := monitorTestTracker(m, now, &C.Metadata{Host: "prior.example"})
	before := m.snapshotConnectionMonitor("", now)
	if len(before.Connections) != 1 {
		t.Fatal("monitor did not retain the active row")
	}
	m.Leave(flow)
	m.ResetRecentlyClosed()
	after := m.snapshotConnectionMonitor(before.Cursor, now.Add(time.Second))
	if after == nil || !after.Full || len(after.Connections) != 0 {
		t.Fatalf("cleared session emitted a terminal row: %#v", after)
	}
}

func TestConnectionsMonitorConcurrentResetFencesOldTrackersAndNodes(t *testing.T) {
	m := testManager()
	old := monitorTestTracker(m, time.Now(), &C.Metadata{Host: "old.example"})
	initial := m.SnapshotConnectionMonitor("")
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 512; i++ {
			old.traffic.downloaded(10)
			old.DownloadTotal.Add(10)
		}
		m.Leave(old)
	}()
	go func() {
		defer wg.Done()
		cursor := initial.Cursor
		for i := 0; i < 128; i++ {
			if delta := m.SnapshotConnectionMonitor(cursor); delta != nil {
				cursor = delta.Cursor
			}
		}
	}()
	m.ResetNodeTraffic()
	next := monitorTestTracker(m, time.Now(), &C.Metadata{Host: "new.example"})
	next.traffic.downloaded(3)
	wg.Wait()
	recovered := m.SnapshotConnectionMonitor(initial.Cursor)
	if !recovered.Full || recovered.Epoch == initial.Epoch || len(recovered.Connections) != 1 ||
		recovered.Connections[0].UUID != next.UUID || (*recovered.NodeTraffic)["edge"] != (NodeTraffic{Download: 3}) {
		t.Fatalf("new session mixed node or connection evidence: %#v", recovered)
	}
	old.traffic.downloaded(999)
	if got := m.SnapshotConnectionMonitor(recovered.Cursor); got != nil {
		t.Fatalf("late traffic changed successor snapshot: %#v", got)
	}
}

var benchmarkConnectionsMonitorWire string

func BenchmarkConnectionsMonitorJSON100Steady(b *testing.B) {
	for _, mode := range []string{"FullEveryTick", "CursorWithHeartbeat", "CursorBetweenHeartbeats"} {
		b.Run(mode, func(b *testing.B) {
			m := testManager()
			start := time.Unix(1_700_000_000, 0)
			now := start
			for i := 0; i < 100; i++ {
				flow := monitorTestTracker(m, start, &C.Metadata{Host: fmt.Sprintf("connection-%d.example", i)})
				flow.traffic.uploaded(int64(i))
				flow.UploadTotal.Add(int64(i))
				flow.transfer.clock = func() time.Time { return now }
			}
			for second := 1; second <= 8; second++ {
				now = start.Add(time.Duration(second) * time.Second)
				m.snapshotWithRecentlyClosed(5*time.Second, now)
			}
			cursor := m.snapshotConnectionMonitor("", now).Cursor
			bytes := int64(0)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				var value any
				if mode == "CursorBetweenHeartbeats" {
					now = start.Add(9 * time.Second)
				} else {
					now = start.Add(time.Duration(9+i) * time.Second)
				}
				if mode == "FullEveryTick" {
					snapshot := m.snapshotWithRecentlyClosed(5*time.Second, now)
					value = struct {
						*Snapshot
						Memory      *uint64                `json:"memory,omitempty"`
						NodeTraffic map[string]NodeTraffic `json:"nodeTraffic"`
					}{Snapshot: snapshot, NodeTraffic: snapshot.NodeTraffic}
				} else {
					delta := m.snapshotConnectionMonitor(cursor, now)
					if delta == nil {
						benchmarkConnectionsMonitorWire = ""
						continue
					}
					value, cursor = delta, delta.Cursor
				}
				payload, err := json.Marshal(value)
				if err != nil {
					b.Fatalf("encode tick %d: %v", i, err)
				}
				benchmarkConnectionsMonitorWire = string(payload)
				bytes += int64(len(payload))
			}
			b.ReportMetric(float64(bytes)/float64(b.N), "JSON-B/op")
		})
	}
}
