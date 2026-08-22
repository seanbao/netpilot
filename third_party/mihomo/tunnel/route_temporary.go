package tunnel

import (
	"context"
	"encoding/hex"
	"strings"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

func validTemporaryRouteSelection(s RouteResolutionSelection) bool {
	if s.SelectionKind == "persistent" {
		return validPersistentRouteSelection(s)
	}
	if !persistentRouteSelectionEmpty(s) {
		return false
	}
	if s.SelectionKind == "" {
		return s.TemporaryRecordID == "" && s.TemporaryRecordRevision == 0 && s.TemporaryExecutionSHA256 == "" && s.TemporaryRoutesEpoch == 0 && s.TemporaryAdmission == nil
	}
	if s.SelectionKind != "temporary" || s.TemporaryAdmission == nil || !s.Enforce || s.TemplateIdentitySHA256 != "" ||
		s.TargetScopeIdentity != "" || s.TargetScopeEpoch != 0 || s.TargetEpoch != 0 || s.TemporaryRecordRevision == 0 || s.TemporaryRoutesEpoch < s.TemporaryRecordRevision ||
		s.SecondaryAdapter != "" || len(s.FallbackAdapters) != 0 || s.HedgeDelayMS != 0 ||
		!validRoutePlanSelectionSHA256(s.TemporaryExecutionSHA256) || s.TemporaryExecutionSHA256 != s.PlanIdentitySHA256 || !validRoutePlanSelectionSHA256(s.CatalogIdentitySHA256) ||
		len(s.TemporaryRecordID) != 37 || !strings.HasPrefix(s.TemporaryRecordID, "ttr1:") || strings.ToLower(s.TemporaryRecordID) != s.TemporaryRecordID {
		return false
	}
	id, err := hex.DecodeString(s.TemporaryRecordID[5:])
	if err != nil {
		return false
	}
	for _, value := range id {
		if value != 0 {
			return true
		}
	}
	return false
}

func clearRouteSelectionMetadata(m *C.Metadata) {
	if m == nil {
		return
	}
	m.RouteCatalogIdentitySHA256, m.RouteTemplateIdentitySHA256 = "", ""
	m.RoutePlanRecommendedAdapter, m.RoutePlanSecondaryAdapter = "", ""
	m.RoutePlanFallbackAdapters, m.RoutePlanFailedAdapters = nil, nil
	m.RoutePlanIdentity, m.RouteOwnerEpoch, m.RoutePlanWinnerAdapter = "", "", ""
	m.RoutePlanGeneration, m.RoutePlanHedgeDelayMS = 0, 0
	m.RouteTargetScopeIdentity = ""
	m.RouteTargetScopeEpoch, m.RouteTargetEpoch = 0, 0
	m.RoutePlanApplied, m.RoutePlanHedged = false, false
	m.RoutePlanValidUntilUnixMS = 0
	m.RoutePlanEnforced, m.RoutePlanSourceBound = false, false
	m.RouteSelectionKind, m.RouteTemporaryRecordID, m.RouteTemporaryExecutionSHA256 = "", "", ""
	m.RouteTemporaryRecordRevision, m.RouteTemporaryRoutesEpoch = 0, 0
	m.RouteTemporaryAdmission = nil
	m.RoutePersistentRecordID, m.RoutePersistentExecutionSHA256 = "", ""
	m.RoutePersistentRecordRevision, m.RoutePersistentRoutesEpoch = 0, 0
	m.RoutePersistentAdmission = nil
	m.RouteFixedRecordID, m.RouteFixedExecutionIdentitySHA256, m.RouteFixedOperationIdentitySHA256 = "", "", ""
	m.RouteFixedAdmission = nil
	m.RouteScopedExecution = nil
	m.RouteTransferTrialAdmission = nil
	m.RouteTransferPathAdmission = nil
	m.RouteTransferTrialIdentitySHA256 = ""
}

func temporaryRouteAdmissionAllows(m *C.Metadata, candidate string) (allowed bool) {
	defer func() {
		if recover() != nil {
			allowed = false
		}
	}()
	if m == nil || m.RouteSelectionKind != "temporary" || m.RouteTemporaryAdmission == nil {
		return false
	}
	return m.RouteTemporaryAdmission.Allows(m, candidate)
}

// Called once before the first adapter attempt, before any business bytes can
// be sent. Retired target directives re-read the CURRENT selector using the
// immutable actual match, without resolving DNS or matching rules a second time.
// A later revocation inside a retry is denied by each-attempt admission instead.
func refreshRetiredTemporaryRoute(ctx context.Context, m *C.Metadata, selected C.Proxy) (C.Proxy, error) {
	if m == nil || !isTargetDirectiveKind(m.RouteSelectionKind) || selected == nil || targetRouteAdmissionAllows(m, selected.Name()) {
		return selected, nil
	}
	return refreshRouteSelection(ctx, m, selected)
}

func refreshRouteSelection(ctx context.Context, m *C.Metadata, selected C.Proxy) (C.Proxy, error) {
	if err := ctx.Err(); err != nil {
		return selected, err
	}
	source := ruleauthority.Source{NativeEpoch: m.RouteAuthorityEpoch, RuleRevision: m.RouteAuthorityRuleRevision, ProxyRevision: m.RouteAuthorityProxyRevision}
	if !ruleauthority.IsCurrent(source) {
		return selected, errRouteCatalogDialRevoked
	}
	configMux.RLock()
	original := proxies[m.RouteOriginalAdapter]
	configMux.RUnlock()
	if !catalogProxyRoutable(original, m) {
		return selected, errRouteCatalogDialRevoked
	}
	target := m.RouteTargetIdentity()
	resolution := RouteResolution{SchemaVersion: RouteResolutionSchemaVersion, AuthoritySource: source,
		RuleSpace: m.RouteRuleSpace, RuleIndex: m.RouteRuleIndex, RuleIndexKnown: m.RouteRuleIndexKnown, RuleFingerprint: m.RouteRuleFingerprint,
		Kind: RouteResolutionKind(m.RouteResolutionKind), Mode: m.RouteResolutionMode, Network: m.NetWork.String(), OriginalAdapter: m.RouteOriginalAdapter,
		MatchedAdapter: m.RouteMatchedAdapter, MatchedAdapterKind: m.RouteMatchedAdapterKind, MatchedAdapterDisposition: m.RouteMatchedAdapterDisposition,
		Host: target.Host, HostSource: target.HostSource, HostConfidence: target.HostConfidence, DNSValidUntilUnixMS: target.DNSValidUntilUnixMS,
		OriginalDestinationIP: target.OriginalIP, DestinationIsFakeIP: target.DestinationIsFakeIP, DestinationPort: m.DstPort}
	if m.DstIP.IsValid() {
		resolution.DestinationIP = m.DstIP.String()
	}
	if _, ok := LookupRouteAuthorityBinding(resolution); !ok {
		return selected, errRouteCatalogDialRevoked
	}
	clearRouteSelectionMetadata(m)
	chosen := applyRouteResolutionSelection(m, original, resolution)
	if !ruleauthority.IsCurrent(source) {
		return selected, errRouteCatalogDialRevoked
	}
	if !m.RoutePlanEnforced {
		// The original YAML route needs no Core plan lease. Bound this ordinary
		// dial to its actual publication and the existing operation timeout.
		deadline, ok := ctx.Deadline()
		if !ok || !time.Now().Before(deadline) {
			return selected, errRouteCatalogDialRevoked
		}
		m.RoutePlanEnforced, m.RoutePlanSourceBound = true, true
		m.RoutePlanValidUntilUnixMS = deadline.UnixMilli()
	}
	return chosen, nil
}
