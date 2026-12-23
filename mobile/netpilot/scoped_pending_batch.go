package netpilot

import (
	"math/bits"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"

	native "github.com/seanbao/netpilot/mobile/mihomo"
)

type pendingOutcome = appservice.RuntimeEnhancementTargetOutcomeWitness

func (c *scopedEnhancementController) beginBatch() {
	c.priorityUsed = false
	c.batch = appservice.NewLearningBatch(len(c.pending))
	for i := range c.positions {
		c.positions[i] = uint8(i)
	}
}

// A failed final source check can make a 64-row batch spend six split
// turns on the first row and then wait a full retry before visiting the
// other targets. Only after a pending result, pull the first expiring
// closures and all their causal predecessors into a single next turn.
// Fresh batches, writer contention and storage errors keep their usual
// transaction and backoff. Reading a deadline never authenticates a row.
func (c *scopedEnhancementController) prioritizeClosingReceipts(now time.Time) bool {
	if c.priorityUsed || len(c.pending) < 2 || len(c.pending) > len(c.positions) {
		return false
	}
	// Protect one split descent plus the normal retry after isolation.
	const horizon = scopedLearningRetry + 6*scopedLearningWindow
	var due uint64
	for i, w := range c.pending {
		stamped, ok := w.(interface{ TerminalObservationRetryUntilUnixMS() int64 })
		if !ok {
			continue
		}
		left := stamped.TerminalObservationRetryUntilUnixMS() - now.UnixMilli()
		if left > 0 && left <= horizon.Milliseconds() && scopedUnsettledTerminal(w) {
			due |= 1 << i
		}
	}
	if due == 0 {
		return false
	}
	if !c.prioritizeReceipts(appservice.ExpiringLearningPrefix(c.pending, due)) {
		return false
	}
	c.priorityUsed = true
	return true
}

// An isolated, unconfirmed receipt can wait behind independent targets.
// Storage errors and controller contention never take this path.
func (c *scopedEnhancementController) deferPendingTarget() {
	c.prioritizeReceipts(appservice.IndependentLearningPrefix(c.pending))
}

// Move witnesses and their original positions together. Do not renew
// deadlines or change the batch owner when retrying a shorter prefix.
func (c *scopedEnhancementController) prioritizeReceipts(due uint64) bool {
	n := bits.OnesCount64(due)
	if n == 0 || n == len(c.pending) {
		return false
	}
	var rows [64]pendingOutcome
	positions := c.positions
	first, rest := 0, n
	for i, w := range c.pending {
		j := rest
		if due&(1<<i) != 0 {
			j = first
			first++
		} else {
			rest++
		}
		rows[j], c.positions[j] = w, positions[i]
	}
	copy(c.pending, rows[:])
	c.retryLimit = n
	c.batch.Rotate()
	return true
}

func (c *scopedEnhancementController) publishBatch() {
	c.batch.Publish()
}

func (c *scopedEnhancementController) position(i int) uint64 {
	return uint64(1) << c.positions[i]
}

// The same retirement check applies both to a dequeue and to a batch
// rejected at a source fence. A TCP terminal owns a native slot, so its
// monotonic Close and owner checks must win over a wall-clock comparison.
func (c *scopedEnhancementController) retireFinishedReceipts() {
	c.filterPending(func(_ int, w pendingOutcome) appservice.LearningDisposition {
		if tcp, ok := w.(*native.ScopedEnhancementTCPOutcome); ok {
			if tcp.RetireFinishedTerminal() {
				return appservice.LearningUnconfirmed
			}
		} else if deadline, ok := w.(interface{ TerminalObservationRetryUntilUnixMS() int64 }); ok {
			if until := deadline.TerminalObservationRetryUntilUnixMS(); until != 0 && time.Now().UnixMilli() >= until {
				return appservice.LearningExpired
			}
		}
		return appservice.LearningPending
	})
}

// Every removal, including expiry and a controller handoff, goes through
// this single stable compaction. Only the original per-row acknowledgement
// may turn a submission into a confirmation. Positions are diagnostic only.
func (c *scopedEnhancementController) filterPending(reason func(int, pendingOutcome) appservice.LearningDisposition) {
	retained := 0
	// A narrowed turn owns specific rows, not a quota to refill from the
	// suffix. Once all its rows retire, the surviving suffix can run alone.
	prefix := c.retryLimit
	for i, w := range c.pending {
		status := reason(i, w)
		if status == appservice.LearningPending {
			c.pending[retained] = w
			c.positions[retained] = c.positions[i]
			retained++
			continue
		}
		if i < c.retryLimit {
			prefix--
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
	c.retryLimit = prefix
}
