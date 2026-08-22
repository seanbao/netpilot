package mihomo

import (
	"sync/atomic"
	"time"
)

// This wrapper observes only the existing packet's first ownership release.
// Payload, source, reply and Drop-once semantics remain those of the fixture.
type scopedUDPSettlementPacket struct {
	*scopedIngressPacket
	started      time.Time
	droppedAfter atomic.Int64
}

func (p *scopedUDPSettlementPacket) Drop() {
	p.once.Do(func() {
		p.droppedAfter.Store(int64(time.Since(p.started)))
		close(p.dropped)
	})
}

func (p *scopedUDPSettlementPacket) waitUntil(deadline time.Time) bool {
	select {
	case <-p.dropped:
		return time.Duration(p.droppedAfter.Load()) <= deadline.Sub(p.started)
	default:
	}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-p.dropped:
		return time.Duration(p.droppedAfter.Load()) <= deadline.Sub(p.started)
	case <-timer.C:
		return false
	}
}
