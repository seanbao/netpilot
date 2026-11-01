package mihomo

import (
	"encoding/json"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

type closeConnectionsResult struct {
	Status      string `json:"status"`
	ClosedCount int    `json:"closedCount"`
	FailedCount int    `json:"failedCount"`
}

// CloseActiveConnectionsJSON closes only the trackers captured for the bound TUN owner.
func CloseActiveConnectionsJSON(expectedOwnerEpoch string) (string, error) {
	result := closeConnectionsResult{Status: "error"}
	if trackers, current := activeTrackersForOwner(expectedOwnerEpoch); current {
		result.ClosedCount, result.FailedCount = statistic.CloseTrackers(trackers)
		switch {
		case result.FailedCount == 0:
			result.Status = "closed"
		case result.ClosedCount > 0:
			result.Status = "partial"
		}
	}
	encoded, err := json.Marshal(result)
	return string(encoded), err
}

func activeTrackersForOwner(expectedOwnerEpoch string) ([]statistic.Tracker, bool) {
	operations.Lock()
	defer operations.Unlock()
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || expectedOwnerEpoch == "" || owner.OwnerEpoch != expectedOwnerEpoch || !owner.currentLocked() {
		return nil, false
	}
	return statistic.DefaultManager.ActiveTrackers(), true
}
