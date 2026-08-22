package statistic

import (
	"os"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	"github.com/metacubex/mihomo/common/xsync"
	"github.com/metacubex/mihomo/component/memory"
)

var DefaultManager *Manager

func init() {
	DefaultManager = &Manager{
		uploadTemp:    atomic.NewInt64(0),
		downloadTemp:  atomic.NewInt64(0),
		uploadBlip:    atomic.NewInt64(0),
		downloadBlip:  atomic.NewInt64(0),
		uploadTotal:   atomic.NewInt64(0),
		downloadTotal: atomic.NewInt64(0),
		pid:           int32(os.Getpid()),
	}

	go DefaultManager.handle()
}

type Manager struct {
	connections    xsync.Map[string, Tracker]
	recentlyClosed xsync.Map[string, recentlyClosedTracker]
	uploadTemp     atomic.Int64
	downloadTemp   atomic.Int64
	uploadBlip     atomic.Int64
	downloadBlip   atomic.Int64
	uploadTotal    atomic.Int64
	downloadTotal  atomic.Int64
	pid            int32
	memory         uint64
}

type recentlyClosedTracker struct {
	info     *TrackerInfo
	closedAt time.Time
}

func (m *Manager) Join(c Tracker) {
	m.recentlyClosed.Delete(c.ID())
	m.connections.Store(c.ID(), c)
}

func (m *Manager) Leave(c Tracker) {
	m.rememberClosed(c.ID(), c.Info(), time.Now())
	m.connections.Delete(c.ID())
}

// RememberClosedInfo publishes a bounded terminal dial record that never reached a live Tracker.
// It is used for pre-handshake adaptive-route failures, where no business byte was transferred.
func (m *Manager) RememberClosedInfo(info *TrackerInfo, closedAt time.Time) {
	if info == nil {
		return
	}
	m.rememberClosed(info.UUID.String(), info, closedAt)
}

func (m *Manager) Get(id string) (c Tracker) {
	if value, ok := m.connections.Load(id); ok {
		c = value
	}
	return
}

func (m *Manager) Range(f func(c Tracker) bool) {
	m.connections.Range(func(key string, value Tracker) bool {
		return f(value)
	})
}

func (m *Manager) PushUploaded(size int64) {
	m.uploadTemp.Add(size)
	m.uploadTotal.Add(size)
}

func (m *Manager) PushDownloaded(size int64) {
	m.downloadTemp.Add(size)
	m.downloadTotal.Add(size)
}

func (m *Manager) Now() (up int64, down int64) {
	return m.uploadBlip.Load(), m.downloadBlip.Load()
}

func (m *Manager) Total() (up, down int64) {
	return m.uploadTotal.Load(), m.downloadTotal.Load()
}

func (m *Manager) Memory() uint64 {
	m.updateMemory()
	return m.memory
}

func (m *Manager) Snapshot() *Snapshot {
	var connections []*TrackerInfo
	m.Range(func(c Tracker) bool {
		connections = append(connections, c.Info())
		return true
	})
	return &Snapshot{
		UploadTotal:   m.uploadTotal.Load(),
		DownloadTotal: m.downloadTotal.Load(),
		Connections:   connections,
		Memory:        m.memory,
	}
}

// SnapshotWithRecentlyClosed retains short-lived trackers long enough for an embedding snapshot
// consumer to observe them. The ordinary controller Snapshot remains active-only.
func (m *Manager) SnapshotWithRecentlyClosed(retention time.Duration) *Snapshot {
	return m.snapshotWithRecentlyClosed(retention, time.Now())
}

func (m *Manager) snapshotWithRecentlyClosed(retention time.Duration, now time.Time) *Snapshot {
	if retention <= 0 {
		return m.Snapshot()
	}
	var connections []*TrackerInfo
	activeIDs := make(map[string]struct{})
	m.connections.Range(func(id string, tracker Tracker) bool {
		activeIDs[id] = struct{}{}
		connections = append(connections, tracker.Info())
		return true
	})
	cutoff := now.Add(-retention)
	m.recentlyClosed.Range(func(id string, closed recentlyClosedTracker) bool {
		if closed.info == nil || closed.closedAt.Before(cutoff) {
			m.recentlyClosed.Delete(id)
			return true
		}
		if _, active := activeIDs[id]; !active {
			connections = append(connections, closed.info)
		}
		return true
	})
	return &Snapshot{
		UploadTotal:   m.uploadTotal.Load(),
		DownloadTotal: m.downloadTotal.Load(),
		Connections:   connections,
		Memory:        m.memory,
	}
}

// ResetRecentlyClosed prevents one embedded runtime session from leaking closed observations into
// its successor after Shutdown.
func (m *Manager) ResetRecentlyClosed() {
	m.recentlyClosed.Range(func(id string, _ recentlyClosedTracker) bool {
		m.recentlyClosed.Delete(id)
		return true
	})
}

func (m *Manager) rememberClosed(id string, info *TrackerInfo, closedAt time.Time) {
	if id == "" || info == nil || closedAt.IsZero() {
		return
	}
	metadata := info.Metadata
	if metadata != nil {
		metadata = metadata.Clone()
	}
	closedAtSnapshot := closedAt
	// Freeze the terminal counters and metadata. Besides making the closure timestamp explicit to
	// embedded snapshot consumers, this prevents a late writer from changing already-published
	// terminal evidence after Leave won the tracker lifecycle.
	terminal := &TrackerInfo{
		UUID:          info.UUID,
		Metadata:      metadata,
		UploadTotal:   atomic.NewInt64(info.UploadTotal.Load()),
		DownloadTotal: atomic.NewInt64(info.DownloadTotal.Load()),
		Start:         info.Start,
		ClosedAt:      &closedAtSnapshot,
		Chain:         append(info.Chain[:0:0], info.Chain...),
		ProviderChain: append(info.ProviderChain[:0:0], info.ProviderChain...),
		Rule:          info.Rule,
		RulePayload:   info.RulePayload,
	}
	m.recentlyClosed.Store(id, recentlyClosedTracker{info: terminal, closedAt: closedAt})
}

func (m *Manager) pruneRecentlyClosed(now time.Time) {
	cutoff := now.Add(-recentlyClosedMaximumRetention)
	m.recentlyClosed.Range(func(id string, closed recentlyClosedTracker) bool {
		if closed.info == nil || closed.closedAt.Before(cutoff) {
			m.recentlyClosed.Delete(id)
		}
		return true
	})
}

func (m *Manager) updateMemory() {
	stat, err := memory.GetMemoryInfo(m.pid)
	if err != nil {
		return
	}
	m.memory = stat.RSS
}

func (m *Manager) ResetStatistic() {
	m.uploadTemp.Store(0)
	m.uploadBlip.Store(0)
	m.uploadTotal.Store(0)
	m.downloadTemp.Store(0)
	m.downloadBlip.Store(0)
	m.downloadTotal.Store(0)
}

func (m *Manager) handle() {
	ticker := time.NewTicker(time.Second)

	for range ticker.C {
		m.uploadBlip.Store(m.uploadTemp.Swap(0))
		m.downloadBlip.Store(m.downloadTemp.Swap(0))
		m.pruneRecentlyClosed(time.Now())
	}
}

const recentlyClosedMaximumRetention = 10 * time.Second

type Snapshot struct {
	DownloadTotal int64          `json:"downloadTotal"`
	UploadTotal   int64          `json:"uploadTotal"`
	Connections   []*TrackerInfo `json:"connections"`
	Memory        uint64         `json:"memory"`
}
