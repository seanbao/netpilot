package mihomo

import (
	"encoding/json"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

type closeConnectionsResult struct {
	Status       string `json:"status"`
	ClosedCount  int    `json:"closedCount"`
	FailedCount  int    `json:"failedCount"`
	PendingCount int    `json:"pendingCount,omitempty"`
}

// CloseActiveConnectionsJSON closes only the trackers captured for the bound TUN owner.
func CloseActiveConnectionsJSON(expectedOwnerEpoch string) (string, error) {
	result := closeConnectionsResult{Status: "error"}
	if batch := closeBatchForOwner(expectedOwnerEpoch); batch != nil {
		result.ClosedCount, result.FailedCount, result.PendingCount = batch.Wait(2500 * time.Millisecond)
		switch {
		case result.PendingCount > 0:
			result.Status = "partial"
		case result.FailedCount == 0:
			result.Status = "closed"
		case result.ClosedCount > 0:
			result.Status = "partial"
		}
	}
	encoded, err := json.Marshal(result)
	return string(encoded), err
}

func closeBatchForOwner(expectedOwnerEpoch string) *statistic.TrackerCloseBatch {
	if !operations.TryLock() {
		return nil
	}
	defer operations.Unlock()
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || expectedOwnerEpoch == "" || owner.OwnerEpoch != expectedOwnerEpoch || !owner.currentLocked() {
		return nil
	}
	if batch := owner.closeBatch; batch != nil {
		select {
		case <-batch.Done():
		default:
			return batch
		}
	}
	owner.closeBatch = statistic.CloseTrackers(statistic.DefaultManager.ActiveTrackers())
	return owner.closeBatch
}
