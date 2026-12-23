package statistic

import (
	"container/heap"
	"time"
)

const (
	recentlyClosedMaximumRetention = 10 * time.Second
	recentlyClosedLimit            = 4096
)

type recentlyClosedTracker struct {
	// Snapshots read info and closedAt without closedMu. Only the index changes.
	id       string
	info     *TrackerInfo
	closedAt time.Time
	index    int
}

func (m *Manager) storeRecentlyClosed(id string, info *TrackerInfo) {
	m.closedMu.Lock()
	defer m.closedMu.Unlock()
	if _, exists := m.recentlyClosed.Load(id); exists {
		return
	}
	entry := &recentlyClosedTracker{id: id, info: info, closedAt: *info.ClosedAt}
	if len(m.closedByTime) == recentlyClosedLimit {
		cutoff := time.Now().Add(-recentlyClosedMaximumRetention)
		m.pruneRecentlyClosedLocked(cutoff)
		if entry.closedAt.Before(cutoff) {
			return
		}
		if len(m.closedByTime) == recentlyClosedLimit {
			if entry.olderThan(m.closedByTime[0]) {
				return
			}
			m.removeOldestClosedLocked()
		}
	}
	m.recentlyClosed.Store(id, entry)
	heap.Push(&m.closedByTime, entry)
}

func (m *Manager) recentlyClosedLen() int {
	m.closedMu.Lock()
	defer m.closedMu.Unlock()
	return len(m.closedByTime)
}

func (m *Manager) deleteRecentlyClosed(id string) {
	m.closedMu.Lock()
	defer m.closedMu.Unlock()
	if len(m.closedByTime) == 0 {
		return
	}
	if entry, found := m.recentlyClosed.LoadAndDelete(id); found {
		heap.Remove(&m.closedByTime, entry.index)
	}
}

func (m *Manager) clearRecentlyClosed() {
	m.closedMu.Lock()
	defer m.closedMu.Unlock()
	if len(m.closedByTime) != 0 {
		m.recentlyClosed.Clear()
	}
	m.closedByTime = nil
}

func (m *Manager) pruneRecentlyClosed(now time.Time) {
	m.closedMu.Lock()
	defer m.closedMu.Unlock()
	m.pruneRecentlyClosedLocked(now.Add(-recentlyClosedMaximumRetention))
}

func (m *Manager) pruneRecentlyClosedLocked(cutoff time.Time) {
	for len(m.closedByTime) != 0 && m.closedByTime[0].closedAt.Before(cutoff) {
		m.removeOldestClosedLocked()
	}
	if len(m.closedByTime) == 0 {
		m.closedByTime = nil
	}
}

func (m *Manager) removeOldestClosedLocked() {
	entry := heap.Pop(&m.closedByTime).(*recentlyClosedTracker)
	m.recentlyClosed.Delete(entry.id)
	if !entry.info.engineSocket() {
		m.monitor.signalActivity()
	}
}

// The heap keeps the soonest-expiring closure at the head even if concurrent
// closes are published out of order.
type recentlyClosedHeap []*recentlyClosedTracker

func (h recentlyClosedHeap) Len() int { return len(h) }

func (h recentlyClosedHeap) Less(i, j int) bool {
	return h[i].olderThan(h[j])
}

func (entry *recentlyClosedTracker) olderThan(other *recentlyClosedTracker) bool {
	order := entry.closedAt.Compare(other.closedAt)
	return order < 0 || order == 0 && entry.id < other.id
}

func (h recentlyClosedHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index, h[j].index = i, j
}

func (h *recentlyClosedHeap) Push(value any) {
	entry := value.(*recentlyClosedTracker)
	entry.index = len(*h)
	*h = append(*h, entry)
}

func (h *recentlyClosedHeap) Pop() any {
	last := len(*h) - 1
	entry := (*h)[last]
	(*h)[last] = nil
	*h = (*h)[:last]
	return entry
}
