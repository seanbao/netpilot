package netpilot

import (
	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

type pendingOutcome = appservice.RuntimeEnhancementTargetOutcomeWitness

func (c *scopedEnhancementController) beginBatch() {
	c.batch = appservice.NewLearningBatch(len(c.pending))
	for i := range c.positions {
		c.positions[i] = uint8(i)
	}
}

func (c *scopedEnhancementController) publishBatch() {
	c.batch.Publish()
}

func (c *scopedEnhancementController) position(i int) uint64 {
	return uint64(1) << c.positions[i]
}

// Every removal, including expiry and a controller handoff, goes through
// this single stable compaction. Only the original per-row acknowledgement
// may turn a submission into a confirmation. Positions are diagnostic only.
func (c *scopedEnhancementController) filterPending(reason func(int, pendingOutcome) appservice.LearningDisposition) {
	retained := 0
	for i, w := range c.pending {
		status := reason(i, w)
		if status == appservice.LearningPending {
			c.pending[retained] = w
			c.positions[retained] = c.positions[i]
			retained++
			continue
		}
		switch row := w.(type) {
		case *native.ScopedEnhancementTCPOutcome:
			status = row.LearningDisposition(status)
		case *native.ScopedEnhancementUDPOutcome:
			status = row.LearningDisposition(status)
		}
		c.batch.Retire(c.positions[i], status)
	}
	clear(c.pending[retained:])
	c.pending = c.pending[:retained]
}
