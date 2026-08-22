package tunnel

import (
	"encoding/hex"
	"strings"

	C "github.com/metacubex/mihomo/constant"
)

func persistentRouteSelectionEmpty(s RouteResolutionSelection) bool {
	return s.PersistentRecordID == "" && s.PersistentRecordRevision == 0 && s.PersistentExecutionSHA256 == "" && s.PersistentRoutesEpoch == 0 && s.PersistentAdmission == nil
}

func validPersistentRouteSelection(s RouteResolutionSelection) bool {
	if s.SelectionKind != "persistent" || s.PersistentAdmission == nil || !s.Enforce || s.TemporaryRecordID != "" || s.TemporaryRecordRevision != 0 || s.TemporaryExecutionSHA256 != "" || s.TemporaryRoutesEpoch != 0 || s.TemporaryAdmission != nil ||
		s.TemplateIdentitySHA256 != "" || s.TargetScopeIdentity != "" || s.TargetScopeEpoch != 0 || s.TargetEpoch != 0 || s.PersistentRecordRevision == 0 || s.PersistentRoutesEpoch < s.PersistentRecordRevision ||
		s.SecondaryAdapter != "" || len(s.FallbackAdapters) != 0 || s.HedgeDelayMS != 0 || !validRoutePlanSelectionSHA256(s.PersistentExecutionSHA256) || s.PersistentExecutionSHA256 != s.PlanIdentitySHA256 ||
		!validRoutePlanSelectionSHA256(s.CatalogIdentitySHA256) || len(s.PersistentRecordID) != 37 || !strings.HasPrefix(s.PersistentRecordID, "prr1:") || strings.ToLower(s.PersistentRecordID) != s.PersistentRecordID {
		return false
	}
	b, err := hex.DecodeString(s.PersistentRecordID[5:])
	if err != nil {
		return false
	}
	for _, v := range b {
		if v != 0 {
			return true
		}
	}
	return false
}

func isTargetDirectiveKind(kind string) bool { return kind == "temporary" || kind == "persistent" }

func targetRouteAdmissionAllows(m *C.Metadata, candidate string) (allowed bool) {
	defer func() {
		if recover() != nil {
			allowed = false
		}
	}()
	if m == nil {
		return false
	}
	if m.RouteSelectionKind == "temporary" {
		return temporaryRouteAdmissionAllows(m, candidate)
	}
	return m.RouteSelectionKind == "persistent" && m.RoutePersistentAdmission != nil && m.RoutePersistentAdmission.Allows(m, candidate)
}
