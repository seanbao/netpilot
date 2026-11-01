package statistic

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

type NodeTraffic struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
}

type nodeTrafficCounter struct {
	upload   atomic.Int64
	download atomic.Int64
}

type nodeTrafficBook struct {
	mu    sync.RWMutex
	nodes map[string]*nodeTrafficCounter
	total *nodeTrafficCounter
}

// SessionTraffic counts a transfer once regardless of its number of hops.
func (m *Manager) SessionTraffic() NodeTraffic {
	book := &m.nodeTraffic
	book.mu.RLock()
	defer book.mu.RUnlock()
	if book.total == nil {
		return NodeTraffic{}
	}
	return NodeTraffic{Upload: book.total.upload.Load(), Download: book.total.download.Load()}
}

func (m *Manager) nodeTrafficSnapshot() map[string]NodeTraffic {
	book := &m.nodeTraffic
	book.mu.RLock()
	defer book.mu.RUnlock()
	return book.snapshotLocked()
}

func (book *nodeTrafficBook) snapshotLocked() map[string]NodeTraffic {
	totals := make(map[string]NodeTraffic, len(book.nodes))
	for name, counter := range book.nodes {
		totals[name] = NodeTraffic{Upload: counter.upload.Load(), Download: counter.download.Load()}
	}
	return totals
}

// ResetNodeTraffic drops the counters for the old embedded TUN. Trackers
// retain the counters they joined with, so their final I/O cannot add to
// the next session's totals.
func (m *Manager) ResetNodeTraffic() {
	m.monitor.mu.Lock()
	defer m.monitor.mu.Unlock()
	m.nodeTraffic.mu.Lock()
	m.nodeTraffic.nodes = nil
	m.nodeTraffic.total = nil
	m.monitor.startsAt = time.Now()
	m.monitor.epoch.Add(1)
	m.monitor.cursor = ""
	m.monitor.rows = nil
	m.monitor.nodeTotals = nil
	m.nodeTraffic.mu.Unlock()
	m.monitor.signalActivity()
}

type trackerTraffic struct {
	manager  *Manager
	counters []*nodeTrafficCounter
}

func (m *Manager) trackTraffic(chain C.Chain, enabled bool, epoch uint64) trackerTraffic {
	if !enabled {
		return trackerTraffic{}
	}
	traffic := trackerTraffic{manager: m}
	book := &m.nodeTraffic
	book.mu.Lock()
	defer book.mu.Unlock()
	if epoch != m.monitor.epoch.Load() {
		return traffic
	}
	if book.nodes == nil {
		book.nodes = make(map[string]*nodeTrafficCounter)
		book.total = &nodeTrafficCounter{}
	}
	traffic.counters = append(traffic.counters, book.total)
	seen := make(map[string]bool, len(chain))
	for _, hop := range chain {
		name := strings.TrimSpace(hop)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		counter := book.nodes[name]
		if counter == nil {
			counter = &nodeTrafficCounter{}
			book.nodes[name] = counter
			m.monitor.signalActivity()
		}
		traffic.counters = append(traffic.counters, counter)
	}
	return traffic
}

func (t trackerTraffic) uploaded(bytes int64) {
	if t.manager == nil || bytes <= 0 {
		return
	}
	t.manager.PushUploaded(bytes)
	for _, counter := range t.counters {
		counter.upload.Add(bytes)
	}
	t.manager.monitor.signalActivity()
}

func (t trackerTraffic) downloaded(bytes int64) {
	if t.manager == nil || bytes <= 0 {
		return
	}
	t.manager.PushDownloaded(bytes)
	for _, counter := range t.counters {
		counter.download.Add(bytes)
	}
	t.manager.monitor.signalActivity()
}
