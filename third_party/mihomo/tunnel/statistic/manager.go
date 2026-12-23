package statistic

import (
	"os"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	"github.com/metacubex/mihomo/common/xsync"
	"github.com/metacubex/mihomo/component/memory"
)

var DefaultManager *Manager

func init() {
	DefaultManager = &Manager{pid: int32(os.Getpid())}
	DefaultManager.wakeChannel()
	go DefaultManager.handle(nil, newManagerTicker)
}

type Manager struct {
	connections    xsync.Map[string, Tracker]
	recentlyClosed xsync.Map[string, *recentlyClosedTracker]
	closedMu       sync.Mutex // Guards writes to recentlyClosed and closedByTime.
	closedByTime   recentlyClosedHeap
	nodeTraffic    nodeTrafficBook
	monitor        connectionMonitor
	wakeOnce       sync.Once
	wakeCh         chan struct{}
	uploadTemp     atomic.Int64
	downloadTemp   atomic.Int64
	uploadBlip     atomic.Int64
	downloadBlip   atomic.Int64
	uploadTotal    atomic.Int64
	downloadTotal  atomic.Int64
	pid            int32
	memory         atomic.Uint64
}

func (m *Manager) Join(c Tracker) {
	id := c.ID()
	m.deleteRecentlyClosed(id)
	m.connections.Store(id, c)
	if info := c.Info(); info.engineSocket() {
		m.monitor.noteEngineConnection(info)
	} else {
		m.monitor.signalActivity()
	}
	m.wake()
}

func (m *Manager) Leave(c Tracker) {
	id := c.ID()
	m.rememberClosed(id, c.Info(), time.Now())
	m.connections.Delete(id)
}

// RememberClosedInfo publishes a bounded terminal dial record that never reached a live Tracker.
// It is used for pre-handshake adaptive-route failures, where no business byte was transferred.
func (m *Manager) RememberClosedInfo(info *TrackerInfo, closedAt time.Time) {
	if info == nil {
		return
	}
	// Bare terminal records do not pass through a tracker constructor. The
	// monitor also fences their original dial start against this epoch.
	m.rememberClosedInEpoch(info.UUID.String(), info, closedAt, m.monitor.epoch.Load())
}

func (m *Manager) Get(id string) (c Tracker) {
	if value, ok := m.connections.Load(id); ok {
		c = value
	}
	return
}

// ActiveCount reads the current tracker total without copying connection metadata.
func (m *Manager) ActiveCount() int { return m.connections.Size() }

func (m *Manager) Range(f func(c Tracker) bool) {
	m.connections.Range(func(key string, value Tracker) bool {
		return f(value)
	})
}

// ActiveTrackers captures the connections to act on before any potentially blocking closes.
func (m *Manager) ActiveTrackers() []Tracker {
	var trackers []Tracker
	m.Range(func(tracker Tracker) bool {
		trackers = append(trackers, tracker)
		return true
	})
	return trackers
}

type TrackerCloseBatch struct {
	mu                      sync.Mutex
	closed, failed, pending int
	workers                 int
	queue                   []Tracker
	captured                map[string]struct{}
	done                    chan struct{}
	retiring                bool
}

func CloseTrackers(trackers []Tracker) *TrackerCloseBatch {
	b := &TrackerCloseBatch{done: make(chan struct{}), captured: make(map[string]struct{})}
	b.Merge(trackers)
	return b
}

// RetireActiveTrackers captures the connections present at this teardown. Repeated
// sweeps share in-flight closes, drop queued sockets that have already left, and
// retain no history of completed IDs while a transport is slow to close.
func (m *Manager) RetireActiveTrackers(previous *TrackerCloseBatch) *TrackerCloseBatch {
	if previous != nil {
		previous.mu.Lock()
		if previous.retiring && previous.captured != nil {
			for _, tracker := range previous.queue {
				delete(previous.captured, tracker.ID())
			}
			previous.pending -= len(previous.queue)
			previous.queue = nil
			previous.mergeLocked(m.ActiveTrackers())
			previous.mu.Unlock()
			return previous
		}
		previous.mu.Unlock()
	}
	b := &TrackerCloseBatch{done: make(chan struct{}), captured: make(map[string]struct{}), retiring: true}
	b.Merge(m.ActiveTrackers())
	return b
}

// Merge adds newly observed tracker IDs to an active close. A completed batch is immutable.
func (b *TrackerCloseBatch) Merge(trackers []Tracker) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.captured == nil {
		return false
	}
	b.mergeLocked(trackers)
	return true
}

func (b *TrackerCloseBatch) mergeLocked(trackers []Tracker) {
	for _, tracker := range trackers {
		id := tracker.ID()
		if _, exists := b.captured[id]; exists {
			continue
		}
		b.captured[id] = struct{}{}
		b.queue = append(b.queue, tracker)
		b.pending++
	}
	if b.pending == 0 {
		b.captured = nil
		close(b.done)
	}
	for i := 0; i < len(b.queue) && b.workers < 16; i++ {
		b.workers++
		go b.run()
	}
}

func (b *TrackerCloseBatch) run() {
	b.mu.Lock()
	defer b.mu.Unlock()
	defer func() { b.workers-- }()
	for len(b.queue) > 0 {
		tracker := b.queue[0]
		b.queue[0] = nil
		b.queue = b.queue[1:]
		b.mu.Unlock()
		err := tracker.Close()
		b.mu.Lock()
		if b.retiring {
			delete(b.captured, tracker.ID())
		}
		if err != nil {
			b.failed++
		} else {
			b.closed++
		}
		b.pending--
		if b.pending == 0 {
			b.captured, b.queue = nil, nil
			close(b.done)
		}
	}
}

func (b *TrackerCloseBatch) Done() <-chan struct{} { return b.done }

// Wait returns confirmed outcomes. Slow closes keep their original snapshot and worker slots.
func (b *TrackerCloseBatch) Wait(timeout time.Duration) (closed, failed, pending int) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-b.done:
	case <-timer.C:
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed, b.failed, b.pending
}

func (m *Manager) PushUploaded(size int64) {
	pending := m.uploadTemp.Add(size)
	m.uploadTotal.Add(size)
	// The first bytes in a sampling interval can wake an idle manager.
	if size != 0 && pending == size {
		m.wake()
	}
}

func (m *Manager) PushDownloaded(size int64) {
	pending := m.downloadTemp.Add(size)
	m.downloadTotal.Add(size)
	if size != 0 && pending == size {
		m.wake()
	}
}

func (m *Manager) Now() (up int64, down int64) {
	return m.uploadBlip.Load(), m.downloadBlip.Load()
}

func (m *Manager) Total() (up, down int64) {
	return m.uploadTotal.Load(), m.downloadTotal.Load()
}

func (m *Manager) Memory() uint64 {
	m.updateMemory()
	return m.memory.Load()
}

func (m *Manager) Snapshot() *Snapshot {
	var connections []*TrackerInfo
	m.Range(func(c Tracker) bool {
		connections = append(connections, c.Info().snapshot(nil))
		return true
	})
	return &Snapshot{
		UploadTotal:   m.uploadTotal.Load(),
		DownloadTotal: m.downloadTotal.Load(),
		Connections:   connections,
		Memory:        m.memory.Load(),
	}
}

// SnapshotWithRecentlyClosed retains short-lived trackers long enough for an embedding snapshot
// consumer to observe them. The ordinary controller Snapshot remains active-only.
func (m *Manager) SnapshotWithRecentlyClosed(retention time.Duration) *Snapshot {
	return m.snapshotWithRecentlyClosed(retention, time.Now())
}

func (m *Manager) snapshotWithRecentlyClosed(retention time.Duration, now time.Time) *Snapshot {
	if retention <= 0 || m.recentlyClosedLen() == 0 {
		snapshot := m.Snapshot()
		snapshot.NodeTraffic = m.nodeTrafficSnapshot()
		return snapshot
	}
	var connections []*TrackerInfo
	activeIDs := make(map[string]struct{})
	m.connections.Range(func(id string, tracker Tracker) bool {
		activeIDs[id] = struct{}{}
		connections = append(connections, tracker.Info().snapshot(nil))
		return true
	})
	cutoff := now.Add(-retention)
	m.recentlyClosed.Range(func(id string, closed *recentlyClosedTracker) bool {
		if closed.info == nil || closed.closedAt.Before(cutoff) {
			return true
		}
		if _, active := activeIDs[id]; !active {
			connections = append(connections, closed.info.snapshot(nil))
		}
		return true
	})
	return &Snapshot{
		UploadTotal:   m.uploadTotal.Load(),
		DownloadTotal: m.downloadTotal.Load(),
		Connections:   connections,
		Memory:        m.memory.Load(),
		NodeTraffic:   m.nodeTrafficSnapshot(),
	}
}

// ResetRecentlyClosed prevents one embedded runtime session from leaking closed observations into
// its successor after Shutdown.
func (m *Manager) ResetRecentlyClosed() {
	m.monitor.mu.Lock()
	defer m.monitor.mu.Unlock()
	m.monitor.cursor = ""
	m.monitor.rows = nil
	m.clearRecentlyClosed()
	m.monitor.signalActivity()
}

func (m *Manager) rememberClosed(id string, info *TrackerInfo, closedAt time.Time) {
	if info != nil {
		m.rememberClosedInEpoch(id, info, closedAt, info.monitorEpoch)
	}
}

func (m *Manager) rememberClosedInEpoch(id string, info *TrackerInfo, closedAt time.Time, epoch uint64) {
	if id == "" || closedAt.IsZero() {
		return
	}
	// Freeze the terminal counters and metadata. Besides making the closure timestamp explicit to
	// embedded snapshot consumers, this prevents a late writer from changing already-published
	// terminal evidence after Leave won the tracker lifecycle.
	terminal := info.snapshot(&closedAt)
	terminal.monitorEpoch = epoch
	m.storeRecentlyClosed(id, terminal)
	if !terminal.engineSocket() {
		m.monitor.signalActivity()
	}
	m.wake()
}

func (m *Manager) updateMemory() {
	stat, err := memory.GetMemoryInfo(m.pid)
	if err != nil {
		return
	}
	m.memory.Store(stat.RSS)
}

func (m *Manager) ResetStatistic() {
	m.uploadTemp.Store(0)
	m.uploadBlip.Store(0)
	m.uploadTotal.Store(0)
	m.downloadTemp.Store(0)
	m.downloadBlip.Store(0)
	m.downloadTotal.Store(0)
}

func (m *Manager) wakeChannel() chan struct{} {
	m.wakeOnce.Do(func() {
		m.wakeCh = make(chan struct{}, 1)
	})
	return m.wakeCh
}

func (m *Manager) wake() {
	select {
	case m.wakeChannel() <- struct{}{}:
	default:
	}
}

func (m *Manager) hasWork() bool {
	return m.uploadTemp.Load() != 0 || m.downloadTemp.Load() != 0 ||
		m.uploadBlip.Load() != 0 || m.downloadBlip.Load() != 0 ||
		m.connections.Size() != 0 || m.recentlyClosedLen() != 0
}

func newManagerTicker() (<-chan time.Time, func()) {
	ticker := time.NewTicker(time.Second)
	return ticker.C, ticker.Stop
}

func (m *Manager) handle(stop <-chan struct{}, startTicker func() (<-chan time.Time, func())) {
	wakeCh := m.wakeChannel()
	for {
		// Writers publish work before signalling. A buffered signal covers
		// activity that starts between this check and the blocking receive.
		for !m.hasWork() {
			select {
			case <-stop:
				return
			case <-wakeCh:
			}
		}

		ticks, stopTicker := startTicker()
		for {
			select {
			case <-stop:
				stopTicker()
				return
			case <-ticks:
				m.uploadBlip.Store(m.uploadTemp.Swap(0))
				m.downloadBlip.Store(m.downloadTemp.Swap(0))
				m.pruneRecentlyClosed(time.Now())
			}
			if !m.hasWork() {
				stopTicker()
				break
			}
		}
	}
}

type Snapshot struct {
	DownloadTotal int64                  `json:"downloadTotal"`
	UploadTotal   int64                  `json:"uploadTotal"`
	Connections   []*TrackerInfo         `json:"connections"`
	Memory        uint64                 `json:"memory"`
	NodeTraffic   map[string]NodeTraffic `json:"-"`
}
