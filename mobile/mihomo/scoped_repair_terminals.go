package mihomo

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/tunnel"
)

// As with ordinary established TCP, reserve a terminal slot at admission.
// The application never takes the consumer mutex. Both repair classes use
// the same worker and wake channel; unrelated UDP / pre-business events
// cannot evict an established socket. Capacity is fixed at construction.
type repairTerminals[T any] struct {
	mu    sync.Mutex // Serializes control-plane drains only.
	slots []atomic.Pointer[T]
	state func(*T) (*tunnel.RouteScopedTCPFlow, bool)
}

const repairUseRetention = 500 * time.Millisecond

func (q *repairTerminals[T]) reserve(row *T) bool {
	native, settled := q.state(row)
	if native == nil || settled || native.ClosedAtUnixMS() != 0 {
		return false
	}
	// Admission is serialized for this one native socket by the tunnel. Other
	// sockets race only on a free slot, never on a shared producer lock.
	for i := range q.slots {
		slot := &q.slots[i]
		prior := slot.Load()
		if prior != nil {
			old, ack := q.state(prior)
			if old == native {
				return false
			}
			if !ack && (old.ClosedAtUnixMS() == 0 || old.ClosedObservationWithin(repairUseRetention)) {
				continue
			}
		}
		if slot.CompareAndSwap(prior, row) {
			return true
		}
	}
	return false
}

// A terminal belongs only to its original handle, until ACK or Close+500ms.
// If a producer already reused this slot, the stale drain cannot clear the
// successor. Matching ACKs mark only the old flow object, never a slot index.
func (q *repairTerminals[T]) closed(yield func(*T, *tunnel.RouteScopedTCPOutcome) bool) {
	for i := range q.slots {
		slot := &q.slots[i]
		row := slot.Load()
		if row == nil {
			continue
		}
		native, acked := q.state(row)
		if acked || native.ClosedAtUnixMS() > 0 && !native.ClosedObservationWithin(repairUseRetention) {
			slot.CompareAndSwap(row, nil)
			continue
		}
		if terminal := native.TerminalOutcome(); terminal != nil && native.ClosedObservationWithin(repairUseRetention) {
			if !yield(row, terminal) {
				return
			}
		}
	}
}
