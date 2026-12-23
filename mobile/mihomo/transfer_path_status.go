package mihomo

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/seanbao/netpilot/internal/routing"
)

// This is read directly by the composed Go reader. Neither Flutter nor Kotlin
// supplies retirement facts. The registry retains one monotonic receipt per
// cohort across snapshot replacement, so failed Core saves can retry safely.
func ReadRuntimeTransferPathRetirementsJSON() (string, error) {
	operations.RLock()
	defer operations.RUnlock()
	owner := currentRouteAuthorityOwner.Load()
	if !owner.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	source := ruleauthority.Read().Source()
	value := struct {
		Owner       *routeAuthorityOwner                  `json:"owner"`
		Source      ruleauthority.Source                  `json:"source"`
		Retirements []routing.RouteTransferPathRetirement `json:"retirements"`
	}{Owner: owner, Source: source, Retirements: []routing.RouteTransferPathRetirement{}}
	if r := owner.transferTrials; r != nil {
		r.mu.Lock()
		now := time.Now()
		for _, f := range r.guards {
			if receipt := f.retired.Load(); receipt != nil && now.Before(f.deadline) && now.UnixMilli() < f.until {
				value.Retirements = append(value.Retirements, *receipt)
			}
		}
		r.mu.Unlock()
	}
	sort.Slice(value.Retirements, func(i, j int) bool {
		return value.Retirements[i].Guard.CohortIdentitySHA256 < value.Retirements[j].Guard.CohortIdentitySHA256
	})
	if !ruleauthority.IsCurrent(source) || !owner.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	data, err := json.Marshal(value)
	return string(data), err
}
