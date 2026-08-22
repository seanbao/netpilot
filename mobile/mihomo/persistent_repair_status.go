package mihomo

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type persistentRepairExecutionWire struct {
	Authority        temporaryTargetAuthorityWire            `json:"authority"`
	Collection       routing.PersistentTargetRouteCollection `json:"collection"`
	LiveRecordIDs    []string                                `json:"live_record_ids"`
	ObservedAtUnixMS int64                                   `json:"observed_at_unix_ms"`
}

func persistentRepairExecutionLocked(now time.Time) (persistentRepairExecutionWire, error) {
	var zero persistentRepairExecutionWire
	authority, err := temporaryTargetAuthorityLocked(now.UnixMilli())
	if err != nil {
		return zero, err
	}
	installed := installedRoutePlanSnapshot.Load()
	if installed == nil || installed.persistent == nil || installed.snapshot.ContentSHA256 != authority.SnapshotIdentitySHA256 || installed.snapshot.CatalogExecution.PersistentTargetRoutes == nil {
		return zero, errRouteAuthorityReadStale
	}
	c := installed.persistent
	if !c.ownerCurrent() {
		return zero, errRouteAuthorityReadStale
	}
	value := persistentRepairExecutionWire{Authority: authority, Collection: *installed.snapshot.CatalogExecution.PersistentTargetRoutes,
		LiveRecordIDs: []string{}, ObservedAtUnixMS: now.UnixMilli()}
	if c.current(now) {
		for _, entry := range value.Collection.Entries {
			_, ok := c.byID[entry.RecordID]
			if ok && now.Before(c.deadline) && entry.IssuedAtUnixMS <= now.UnixMilli() && now.UnixMilli() < entry.ValidUntilUnixMS {
				value.LiveRecordIDs = append(value.LiveRecordIDs, entry.RecordID)
			}
		}
	}
	sort.Strings(value.LiveRecordIDs)
	after, err := temporaryTargetAuthorityLocked(now.UnixMilli())
	if err != nil || after != authority || installedRoutePlanSnapshot.Load() != installed {
		return zero, errRouteAuthorityReadStale
	}
	// Authority reads may wait for lifecycle state. That wait cannot extend
	// eligibility past the saved monotonic or snapshot deadline.
	finished := time.Now()
	if !c.ownerCurrent() || routePlanSnapshotValidUntil(installed.snapshot) <= finished.UnixMilli() {
		return zero, errRouteAuthorityReadStale
	}
	if len(value.LiveRecordIDs) > 0 {
		if !c.current(finished) {
			return zero, errRouteAuthorityReadStale
		}
		for _, entry := range value.Collection.Entries {
			for _, id := range value.LiveRecordIDs {
				if entry.RecordID == id && (!finished.Before(c.deadline) || entry.ValidUntilUnixMS <= finished.UnixMilli()) {
					return zero, errRouteAuthorityReadStale
				}
			}
		}
	}
	value.ObservedAtUnixMS = finished.UnixMilli()
	return value, nil
}

// This reports installation eligibility only. Per-flow target, current group,
// protocol and every-attempt checks still govern dialing; no traffic is sent.
func RuntimePersistentRepairExecutionJSON() (string, error) {
	operations.Lock()
	defer operations.Unlock()
	value, err := persistentRepairExecutionLocked(time.Now())
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(value)
	return string(encoded), err
}

func ValidateRuntimePersistentRepairExecutionJSON(expected string) error {
	if len(expected) == 0 || len(expected) > routing.MaxPersistentTargetCollectionBytes+8*1024 {
		return errRouteAuthorityReadStale
	}
	var prior persistentRepairExecutionWire
	if json.Unmarshal([]byte(expected), &prior) != nil || prior.ObservedAtUnixMS <= 0 {
		return errRouteAuthorityReadStale
	}
	operations.Lock()
	defer operations.Unlock()
	now := time.Now()
	if prior.ObservedAtUnixMS > now.UnixMilli() {
		return errRouteAuthorityReadStale
	}
	current, err := persistentRepairExecutionLocked(now)
	if err != nil {
		return err
	}
	// Compare canonical content, including the live membership after expiry,
	// while preserving the read's timestamp. Unknown/duplicate JSON differs.
	current.ObservedAtUnixMS = prior.ObservedAtUnixMS
	encoded, err := json.Marshal(current)
	if err != nil || string(encoded) != expected {
		return errRouteAuthorityReadStale
	}
	return nil
}
