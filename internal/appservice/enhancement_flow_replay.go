package appservice

import "container/heap"

// An entry protects one exact key against replay after a durable Close.
// The two bounded orders share the same entry and never retain a socket,
// native witness or flow. Neither queue participates in route selection.
type runtimeScopedFlowTombstone struct {
	key                             runtimeScopedFlowReplayKey
	StartedUnixNS, ValidUntilUnixMS int64
	startIndex, deadlineIndex       int
}

// A long-lived connection may finish after a newer one. A DNS deadline
// can also expire out of order. Keep both minima without scanning every
// retained key on every Close after the first 1024. All changes are made
// inside the existing flowsMu admission/retirement critical section.
type scopedReplayOrder struct {
	byDeadline bool
	rows       []*runtimeScopedFlowTombstone
}

func (q *scopedReplayOrder) Len() int { return len(q.rows) }
func (q *scopedReplayOrder) Less(i, j int) bool {
	if q.byDeadline {
		return q.rows[i].ValidUntilUnixMS < q.rows[j].ValidUntilUnixMS
	}
	return q.rows[i].StartedUnixNS < q.rows[j].StartedUnixNS
}
func (q *scopedReplayOrder) set(i int, t *runtimeScopedFlowTombstone) {
	q.rows[i] = t
	if q.byDeadline {
		t.deadlineIndex = i
	} else {
		t.startIndex = i
	}
}
func (q *scopedReplayOrder) Swap(i, j int) {
	a, b := q.rows[i], q.rows[j]
	q.set(i, b)
	q.set(j, a)
}
func (q *scopedReplayOrder) Push(v any) {
	q.rows = append(q.rows, nil)
	q.set(len(q.rows)-1, v.(*runtimeScopedFlowTombstone))
}
func (q *scopedReplayOrder) Pop() any {
	i := len(q.rows) - 1
	t := q.rows[i]
	q.rows[i] = nil
	q.rows = q.rows[:i]
	return t
}

func (c *runtimeEnhancementTargetLearningStore) removeFlowTombstone(t *runtimeScopedFlowTombstone) {
	heap.Remove(&c.flowStarts, t.startIndex)
	heap.Remove(&c.flowDeadlines, t.deadlineIndex)
	delete(c.flowTombstones, t.key)
}

func pruneScopedFlowTombstones(c *runtimeEnhancementTargetLearningStore, now int64) {
	for c.flowDeadlines.Len() > 0 && c.flowDeadlines.rows[0].ValidUntilUnixMS <= now {
		c.removeFlowTombstone(c.flowDeadlines.rows[0])
	}
}

func (c *runtimeEnhancementTargetLearningStore) retainFlowTombstone(key runtimeScopedFlowReplayKey, start, deadline int64) {
	if c.flowTombstones == nil {
		// Allocate the two pointer tables and the map only on the first
		// durable close. Growing and rehashing them midway through a burst
		// can otherwise hold the admission lock across a short connection.
		c.flowTombstones = make(map[runtimeScopedFlowReplayKey]*runtimeScopedFlowTombstone, maxRuntimeTargetTransferStreams)
		c.flowStarts.rows = make([]*runtimeScopedFlowTombstone, 0, maxRuntimeTargetTransferStreams)
		c.flowDeadlines = scopedReplayOrder{byDeadline: true, rows: make([]*runtimeScopedFlowTombstone, 0, maxRuntimeTargetTransferStreams)}
	}
	t := c.flowTombstones[key]
	if t != nil {
		c.removeFlowTombstone(t)
	}
	if len(c.flowTombstones) == maxRuntimeTargetTransferStreams {
		// As with insert-then-prune, include the incoming timestamp and
		// remove its entire tie group. The floor only rejects new admission,
		// never an older live stream or its pending windows.
		c.flowAdmissionFloor = max(c.flowAdmissionFloor, min(start, c.flowStarts.rows[0].StartedUnixNS))
		for c.flowStarts.Len() > 0 && c.flowStarts.rows[0].StartedUnixNS <= c.flowAdmissionFloor {
			t = c.flowStarts.rows[0]
			c.removeFlowTombstone(t)
		}
		if start <= c.flowAdmissionFloor {
			return
		}
	}
	// Removed rows cannot escape flowsMu. Reuse one only after it is out
	// of both orders and the exact-key map. Do not pool expired history.
	if t == nil {
		t = new(runtimeScopedFlowTombstone)
	}
	*t = runtimeScopedFlowTombstone{key: key, StartedUnixNS: start, ValidUntilUnixMS: deadline}
	c.flowTombstones[key] = t
	heap.Push(&c.flowStarts, t)
	heap.Push(&c.flowDeadlines, t)
}
