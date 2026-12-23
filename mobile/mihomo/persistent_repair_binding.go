package mihomo

import (
	"encoding/json"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// Called only by the trusted in-process Core catalog reader. This bounded
// control-lane inspection neither dials nor changes the original rules.
func ReadRuntimePersistentRepairBinding(captureID, profileID, configurationRevision string) (string, error) {
	operations.RLock()
	defer operations.RUnlock()
	session := currentRouteAuthorityRead
	if session == nil || session.header.CaptureID != captureID || !session.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	projection, err := captureRuleRepairProjection(profileID, configurationRevision, session.header.LoadedArtifactSHA256)
	if err != nil {
		return "", err
	}
	binding := rulerepair.PersistentRepairSourceBinding(projection.snapshot)
	if !projection.native.Current() || !session.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	return binding, nil
}

// Full definitions are read once for a new Core issuance, independently from
// the lightweight content check used before a cached plan can be returned.
func ReadRuntimePersistentRepairInspectionJSON(captureID, profileID, configurationRevision string) (string, error) {
	operations.RLock()
	defer operations.RUnlock()
	session := currentRouteAuthorityRead
	if session == nil || session.header.CaptureID != captureID || !session.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	projection, err := captureRuleRepairProjection(profileID, configurationRevision, session.header.LoadedArtifactSHA256)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(projection.snapshot.Input())
	if err != nil {
		return "", err
	}
	if len(b) > rulerepair.MaxPersistentRepairSourceBytes || !projection.native.Current() || !session.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	return string(b), nil
}
