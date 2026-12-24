package appservice

import "time"

type openingResult uint8

const (
	openingOK openingResult = iota
	openingNoop
	openingWorkerBusy
	openingConnectionBusy
	openingStateBusy
	openingBudget
	openingViewChanged
	openingBaseChanged
	openingIneligible
	openingFailed
)

// All timing and row denominators count completed attempts, including
// immediate rejections. A sample can begin before the reporting window.
func (result openingResult) finish(start time.Time, batch []openingUpdate) {
	elapsed := time.Since(start)
	shadowCounts.writeMicros.Add(elapsed.Microseconds())
	switch {
	case elapsed <= time.Millisecond:
		shadowCounts.writeWithinOne.Add(1)
	case elapsed <= 5*time.Millisecond:
		shadowCounts.writeWithinFive.Add(1)
	case elapsed <= 20*time.Millisecond:
		shadowCounts.writeWithinTwenty.Add(1)
	default:
		shadowCounts.writeOverTwenty.Add(1)
	}
	shadowCounts.writeRows.Add(int64(len(batch)))
	for _, update := range batch {
		if update.seed != nil {
			switch result {
			case openingNoop, openingIneligible, openingBaseChanged:
				update.seed.status.Store(recoveryDone)
			default:
				update.seed.finish(result == openingOK)
			}
		}
		if result != openingOK && result != openingNoop && update.row.winner == "" {
			shadowCounts.writeVetoDropped.Add(1)
		}
	}
	switch result {
	case openingOK:
		shadowCounts.writeCommitted.Add(1)
		return
	case openingNoop:
		shadowCounts.writeNoop.Add(1)
		return
	case openingWorkerBusy:
		shadowCounts.writeWorkerBusy.Add(1)
	case openingConnectionBusy:
		shadowCounts.writeConnectionBusy.Add(1)
	case openingStateBusy:
		shadowCounts.writeStateBusy.Add(1)
	case openingBudget:
		shadowCounts.writeBudget.Add(1)
	case openingViewChanged:
		shadowCounts.writeViewChanged.Add(1)
	case openingBaseChanged:
		shadowCounts.writeBaseChanged.Add(1)
	case openingIneligible:
		shadowCounts.writeIneligible.Add(1)
	}
	shadowCounts.writeDroppedRows.Add(int64(len(batch)))
	switch result {
	case openingWorkerBusy, openingConnectionBusy, openingStateBusy, openingBudget:
		shadowCounts.writeBusy.Add(1)
	case openingViewChanged, openingBaseChanged, openingIneligible:
		shadowCounts.writeStale.Add(1)
	default:
		shadowCounts.writeFailed.Add(1)
	}
}
