package statistic

import (
	"bytes"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

const (
	connectionMonitorHeartbeat = 10 * time.Second
	trialMonitorLifetime       = 60 * time.Second
	trialMonitorWindowBatch    = 4
)

// One Android connection monitor owns the latest cursor. Loss, reuse or a
// mismatch requests a complete catchup without a second retained tracker set.
type connectionMonitor struct {
	mu                 sync.Mutex
	epoch              atomic.Uint64
	startsAt           time.Time
	cursor             string
	sequence           uint64
	scan               uint64
	rows               map[string]connectionMonitorRow
	nodeTotals         map[string]NodeTraffic
	idleWaiter         atomic.Pointer[ConnectionMonitorWaiter]
	innerTCP, innerUDP atomic.Int64
}

// The Android poller arms before taking a snapshot. A change racing the snapshot
// remains signalled until Wait, even if the entire flow has closed by then.
type ConnectionMonitorWaiter struct {
	monitor *connectionMonitor
	changed chan struct{}
	closed  chan struct{}
	once    sync.Once
}

func (m *Manager) NewConnectionMonitorWaiter() *ConnectionMonitorWaiter {
	return &ConnectionMonitorWaiter{monitor: &m.monitor, changed: make(chan struct{}, 1), closed: make(chan struct{})}
}

func (w *ConnectionMonitorWaiter) Arm() bool {
	select {
	case <-w.changed:
	default:
	}
	if !w.monitor.idleWaiter.CompareAndSwap(nil, w) {
		return false
	}
	select {
	case <-w.closed:
		w.Disarm()
		return false
	default:
		return true
	}
}

func (w *ConnectionMonitorWaiter) Wait() {
	select {
	case <-w.changed:
	case <-w.closed:
	}
}

func (w *ConnectionMonitorWaiter) Disarm() { w.monitor.idleWaiter.CompareAndSwap(w, nil) }

func (w *ConnectionMonitorWaiter) Close() {
	w.once.Do(func() { close(w.closed) })
	w.Disarm()
}

func (m *connectionMonitor) signalActivity() {
	if w := m.idleWaiter.Load(); w != nil && m.idleWaiter.CompareAndSwap(w, nil) {
		select {
		case w.changed <- struct{}{}:
		default:
		}
	}
}

type connectionMonitorRow struct {
	info             *TrackerInfo
	seen             uint64
	terminal         bool
	emittedAt        time.Time
	upload, download int64
	windowSequence   int64
	trial            bool
}

type ConnectionMonitorEvent struct {
	*TrackerInfo
	State                 string `json:"state"`
	AndroidOwnerVerified  bool   `json:"androidOwnerVerified,omitempty"`
	StallFallbackRecorded bool   `json:"stallFallbackRecorded,omitempty"`
}

// Embedded monitors describe application requests. Keep bootstrap DNS,
// proxydialers and other engine-created sockets in native snapshots and
// lifecycle management, but not in application outcomes. A missing rule,
// owner, SNI or basis is never by itself evidence of an internal socket.
func (i *TrackerInfo) engineSocket() bool {
	return i != nil && i.Metadata != nil && i.Metadata.Type == C.INNER
}

func (m *Manager) AppendEngineConnectionCounts(stats map[string]int64) {
	stats["tcpEngineConnections"] = m.monitor.innerTCP.Load()
	stats["udpEngineConnections"] = m.monitor.innerUDP.Load()
}

type ConnectionMonitorSnapshot struct {
	Epoch       string                   `json:"epoch"`
	Cursor      string                   `json:"cursor"`
	Full        bool                     `json:"full"`
	Connections []ConnectionMonitorEvent `json:"connections,omitempty"`
	NodeTraffic *map[string]NodeTraffic  `json:"nodeTraffic,omitempty"`
}

// SnapshotConnectionMonitor returns nil when the supplied cursor is still
// current and there is nothing to publish. Its rows are detached on emission.
func (m *Manager) SnapshotConnectionMonitor(cursor string) *ConnectionMonitorSnapshot {
	snapshot := m.snapshotConnectionMonitor(cursor, time.Now())
	// Read Core only after releasing the native monitor lock.
	if snapshot != nil {
		for i := range snapshot.Connections {
			event := &snapshot.Connections[i]
			if event.ClosedAt != nil && event.Metadata != nil && event.Metadata.RecordedStallFallback != nil &&
				event.UploadTotal.Load() > 0 && event.DownloadTotal.Load() == 0 && event.ClosedAt.Sub(event.Start) >= 5*time.Second {
				event.StallFallbackRecorded = event.Metadata.RecordedStallFallback()
			}
		}
	}
	return snapshot
}

func (m *Manager) snapshotConnectionMonitor(cursor string, now time.Time) *ConnectionMonitorSnapshot {
	monitor := &m.monitor
	monitor.mu.Lock()
	defer monitor.mu.Unlock()
	epoch := monitor.epoch.Load()
	full := cursor == "" || cursor != monitor.cursor
	previousRows := monitor.rows
	if full {
		monitor.rows = make(map[string]connectionMonitorRow)
	}
	monitor.scan++
	scan := monitor.scan
	var events []ConnectionMonitorEvent
	m.connections.Range(func(id string, tracker Tracker) bool {
		info := tracker.Info()
		if info.monitorEpoch != epoch || info.engineSocket() {
			return true
		}
		row := monitor.rows[id]
		if row.terminal {
			// Leave publishes its frozen record before removing the live entry.
			return true
		}
		state := "active"
		if row.info != info || row.emittedAt.IsZero() {
			row = connectionMonitorRow{info: info, trial: monitorTrialBound(info.Metadata)}
			state = "new"
		}
		if snapshot := info.monitorActive(&row, now); snapshot != nil {
			events = append(events, ConnectionMonitorEvent{TrackerInfo: snapshot, State: state})
		}
		row.seen = scan
		monitor.rows[id] = row
		return true
	})

	if m.recentlyClosedLen() != 0 {
		cutoff := now.Add(-recentlyClosedMaximumRetention)
		m.recentlyClosed.Range(func(id string, closed *recentlyClosedTracker) bool {
			info := closed.info
			if info == nil || info.monitorEpoch != epoch || info.engineSocket() || info.Start.Before(monitor.startsAt) || closed.closedAt.Before(cutoff) {
				return true
			}
			row := monitor.rows[id]
			if !row.terminal {
				events = append(events, ConnectionMonitorEvent{TrackerInfo: info.snapshot(nil), State: "closed"})
			}
			monitor.rows[id] = connectionMonitorRow{info: info, seen: scan, terminal: true}
			return true
		})
	}
	for id, row := range previousRows {
		if row.seen == scan {
			continue
		}
		if full {
			if _, seen := monitor.rows[id]; seen {
				continue
			}
		}
		if row.terminal {
			delete(monitor.rows, id)
			continue
		}
		// Range is concurrent with Join/Leave. Recheck membership before
		// settling a missed row. An expired terminal still has its frozen
		// counters and timestamp in the original tracker's sampler.
		if _, active := m.connections.Load(id); active {
			continue
		}
		info := row.info
		if closed, ok := m.recentlyClosed.Load(id); ok {
			info = closed.info
		}
		snapshot := info.snapshot(nil)
		if snapshot.ClosedAt == nil {
			closedAt := now
			snapshot.ClosedAt = &closedAt
		}
		events = append(events, ConnectionMonitorEvent{TrackerInfo: snapshot, State: "closed"})
		monitor.rows[id] = connectionMonitorRow{info: info, seen: scan, terminal: true}
	}

	nodes := m.monitorNodeTraffic(monitor, full)
	if !full && len(events) == 0 && nodes == nil {
		return nil
	}
	for i := range events {
		metadata := events[i].Metadata
		events[i].AndroidOwnerVerified = metadata != nil && metadata.AndroidOwnerVerified
	}
	slices.SortFunc(events, func(left, right ConnectionMonitorEvent) int {
		if left.ClosedAt == nil && right.ClosedAt != nil {
			return -1
		}
		if left.ClosedAt != nil && right.ClosedAt == nil {
			return 1
		}
		return bytes.Compare(left.UUID[:], right.UUID[:])
	})
	monitor.sequence++
	epochText := strconv.FormatUint(epoch, 10)
	monitor.cursor = epochText + ":" + strconv.FormatUint(monitor.sequence, 10)
	return &ConnectionMonitorSnapshot{
		Epoch: epochText, Cursor: monitor.cursor, Full: full, Connections: events, NodeTraffic: nodes,
	}
}

func (m *Manager) monitorNodeTraffic(monitor *connectionMonitor, full bool) *map[string]NodeTraffic {
	book := &m.nodeTraffic
	book.mu.RLock()
	defer book.mu.RUnlock()
	if !full && len(book.nodes) == len(monitor.nodeTotals) {
		changed := false
		for name, counter := range book.nodes {
			previous, exists := monitor.nodeTotals[name]
			if !exists || previous.Upload != counter.upload.Load() || previous.Download != counter.download.Load() {
				changed = true
				break
			}
		}
		if !changed {
			return nil
		}
	}
	totals := book.snapshotLocked()
	monitor.nodeTotals = maps.Clone(totals)
	return &totals
}

func (info *TrackerInfo) monitorActive(row *connectionMonitorRow, now time.Time) *TrackerInfo {
	windows := info.TransferWindows
	var upload, download int64
	if sampler := info.transfer; sampler != nil {
		sampler.mu.Lock()
		defer sampler.mu.Unlock()
		if sampler.closedAt != nil {
			return nil // The recently closed scan owns the terminal event.
		}
		upload, download = sampler.sampleLocked(info, false)
		windows = sampler.windows
	} else {
		upload, download = info.UploadTotal.Load(), info.DownloadTotal.Load()
	}
	var sequence int64
	if len(windows) != 0 {
		sequence = windows[len(windows)-1].Sequence
	}
	age := now.Sub(info.Start)
	// Ordinary idle windows ride the heartbeat. A trial needs four-window
	// updates so its eight-slot ring can never overwrite unreported evidence
	// during normal one-second polling.
	trialProgress := row.trial &&
		age >= 0 && age < trialMonitorLifetime && sequence >= row.windowSequence &&
		sequence-row.windowSequence >= trialMonitorWindowBatch
	// A silent, unanswered TCP request has no counter change at six seconds.
	// Emit one active observation at that boundary, ahead of the idle heartbeat.
	stallAge := 6 * time.Second
	stallBoundary := info.Metadata != nil && info.Metadata.NetWork == C.TCP && upload > 0 && download == 0 &&
		age >= stallAge && row.emittedAt.Before(info.Start.Add(stallAge))
	if !row.emittedAt.IsZero() && !stallBoundary && now.UnixMilli() >= row.emittedAt.UnixMilli() &&
		now.Sub(row.emittedAt) < connectionMonitorHeartbeat &&
		row.upload == upload && row.download == download && !trialProgress &&
		!(sequence == 0 && row.windowSequence != 0) {
		return nil
	}
	row.emittedAt, row.upload, row.download, row.windowSequence = now, upload, download, sequence
	return info.detachedSnapshot(upload, download, nil, slices.Clone(windows))
}

var (
	monitorTrialIdentity = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	monitorTrialAttempt  = regexp.MustCompile(`^[0-9a-f]{32}:([1-9][0-9]{0,19})$`)
	monitorTrialOwner    = regexp.MustCompile(`^rm1:([0-9a-f]{32}):([1-9][0-9]{0,18})$`)
)

func monitorTrialBound(metadata *C.Metadata) bool {
	if metadata == nil || !monitorTrialIdentity.MatchString(metadata.RouteTransferTrialIdentitySHA256) {
		return false
	}
	attempt := monitorTrialAttempt.FindStringSubmatch(metadata.RouteAttemptID)
	owner := monitorTrialOwner.FindStringSubmatch(metadata.RouteAttemptOwnerEpoch)
	if attempt == nil || owner == nil || strings.Trim(owner[1], "0") == "" {
		return false
	}
	_, attemptErr := strconv.ParseUint(attempt[1], 10, 64)
	_, ownerErr := strconv.ParseUint(owner[2], 10, 63)
	return attemptErr == nil && ownerErr == nil
}

func (m *connectionMonitor) noteEngineConnection(i *TrackerInfo) {
	switch i.Metadata.NetWork {
	case C.TCP:
		m.innerTCP.Add(1)
	case C.UDP:
		m.innerUDP.Add(1)
	}
}
