package mihomo

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type temporaryTargetExecutionWire struct {
	Authority        temporaryTargetAuthorityWire           `json:"authority"`
	Collection       routing.TemporaryTargetRouteCollection `json:"collection"`
	LiveRecordIDs    []string                               `json:"live_record_ids"`
	ObservedAtUnixMS int64                                  `json:"observed_at_unix_ms"`
}

func temporaryTargetExecutionLocked(now time.Time) (temporaryTargetExecutionWire, error) {
	var zero temporaryTargetExecutionWire
	authority, err := temporaryTargetAuthorityLocked(now.UnixMilli())
	if err != nil {
		return zero, err
	}
	installed := installedRoutePlanSnapshot.Load()
	if installed == nil || installed.temporary == nil || installed.snapshot.ContentSHA256 != authority.SnapshotIdentitySHA256 || installed.snapshot.CatalogExecution.TemporaryTargetRoutes == nil {
		return zero, errRouteAuthorityReadStale
	}
	c := installed.temporary
	if !c.ownerCurrent() {
		return zero, errRouteAuthorityReadStale
	}
	value := temporaryTargetExecutionWire{Authority: authority, Collection: *installed.snapshot.CatalogExecution.TemporaryTargetRoutes,
		LiveRecordIDs: []string{}, ObservedAtUnixMS: now.UnixMilli()}
	if c.current(now.UnixMilli(), now) {
		for _, entry := range value.Collection.Entries {
			fence, ok := c.records[entry.Record.RecordID]
			if ok && now.Before(fence.deadline) && entry.IssuedAtUnixMS <= now.UnixMilli() && now.UnixMilli() < entry.ValidUntilUnixMS {
				value.LiveRecordIDs = append(value.LiveRecordIDs, entry.Record.RecordID)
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
		if !c.current(finished.UnixMilli(), finished) {
			return zero, errRouteAuthorityReadStale
		}
		for _, entry := range value.Collection.Entries {
			for _, id := range value.LiveRecordIDs {
				if entry.Record.RecordID == id && (!finished.Before(c.records[id].deadline) || entry.ValidUntilUnixMS <= finished.UnixMilli()) {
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
func RuntimeTemporaryTargetExecutionJSON() (string, error) {
	operations.Lock()
	defer operations.Unlock()
	value, err := temporaryTargetExecutionLocked(time.Now())
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(value)
	return string(encoded), err
}

func ValidateRuntimeTemporaryTargetExecutionJSON(expected string) error {
	if len(expected) == 0 || len(expected) > 300*1024 {
		return errRouteAuthorityReadStale
	}
	var prior temporaryTargetExecutionWire
	if json.Unmarshal([]byte(expected), &prior) != nil || prior.ObservedAtUnixMS <= 0 {
		return errRouteAuthorityReadStale
	}
	operations.Lock()
	defer operations.Unlock()
	now := time.Now()
	if prior.ObservedAtUnixMS > now.UnixMilli() {
		return errRouteAuthorityReadStale
	}
	current, err := temporaryTargetExecutionLocked(now)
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
