package tunnel

import (
	"strings"
	"unicode/utf8"

	C "github.com/metacubex/mihomo/constant"
)

func fixedRouteSelectionEmpty(s RouteResolutionSelection) bool {
	return s.FixedRecordID == "" && s.FixedExecutionIdentitySHA256 == "" && s.FixedOperationIdentitySHA256 == "" && s.FixedAdmission == nil
}

func validRouteOperationSelection(s RouteResolutionSelection) bool {
	if s.SelectionKind != "fixed_rule" {
		return fixedRouteSelectionEmpty(s) && validTemporaryRouteSelection(s)
	}
	return s.Enforce && s.FixedAdmission != nil && s.FixedRecordID != "" &&
		s.FixedRecordID == strings.TrimSpace(s.FixedRecordID) && len(s.FixedRecordID) <= 256 && utf8.ValidString(s.FixedRecordID) && !strings.ContainsAny(s.FixedRecordID, "\x00\r\n") &&
		validRoutePlanSelectionSHA256(s.FixedExecutionIdentitySHA256) && validRoutePlanSelectionSHA256(s.FixedOperationIdentitySHA256) &&
		s.PlanIdentitySHA256 == s.FixedOperationIdentitySHA256 && validRoutePlanSelectionSHA256(s.CatalogIdentitySHA256) && s.NativeEpoch != 0 &&
		s.TemplateIdentitySHA256 == "" && s.TargetScopeIdentity == "" && s.TargetScopeEpoch == 0 && s.TargetEpoch == 0 &&
		s.TemporaryRecordID == "" && s.TemporaryRecordRevision == 0 && s.TemporaryExecutionSHA256 == "" && s.TemporaryRoutesEpoch == 0 && s.TemporaryAdmission == nil &&
		persistentRouteSelectionEmpty(s) && s.TransferTrialAdmission == nil && s.TransferPathAdmission == nil &&
		s.SecondaryAdapter == "" && len(s.FallbackAdapters) == 0 && s.HedgeDelayMS == 0
}

// Only fixed operations may bind a genuine unmatched DIRECT resolution. All
// other execution kinds still require the actual original catalog row.
func selectionSourceMatchesResolution(s RouteResolutionSelection, r RouteResolution) bool {
	if s.NativeEpoch == 0 || s.NativeEpoch != r.AuthoritySource.NativeEpoch ||
		s.RuleRevision != r.AuthoritySource.RuleRevision || s.ProxyRevision != r.AuthoritySource.ProxyRevision ||
		s.RuleSpace != r.RuleSpace || s.RuleIndexKnown != r.RuleIndexKnown || s.RuleIndex != r.RuleIndex {
		return false
	}
	if s.SelectionKind != "fixed_rule" {
		return s.RuleIndexKnown && r.RuleIndexKnown
	}
	ctx := r.nativeRuleContext
	plain := r
	plain.nativeRuleContext = nil
	if ctx == nil || plain != ctx.resolution || !ctx.matchesMetadata() || r.Mode != Rule.String() || r.MatchedAdapterDisposition != "route" {
		return false
	}
	matched := ctx.lastMatch.Load()
	if matched == nil || matched.adapter != s.Adapter {
		return false
	}
	if r.Kind == RouteResolutionUnmatched {
		return !r.RuleIndexKnown && r.RuleIndex == 0 && r.RuleSpace == "" && r.OriginalAdapter == "DIRECT" && r.MatchedAdapter == "DIRECT" && r.MatchedAdapterKind == C.Direct.String()
	}
	return r.RuleIndexKnown && (r.Kind == RouteResolutionConcreteRule || r.Kind == RouteResolutionProfileFallback)
}

func (ctx *routeNativeRuleContext) matchesMetadata() bool {
	if ctx == nil || ctx.metadata == nil {
		return false
	}
	m, r := ctx.metadata, ctx.resolution
	return m.RouteTargetIdentity() == ctx.target && m.DstPort == ctx.port && m.NetWork == ctx.network &&
		m.RouteResolutionKind == string(r.Kind) && m.RouteResolutionMode == r.Mode && m.RouteOriginalAdapter == r.OriginalAdapter && m.RouteRuleFingerprint == r.RuleFingerprint &&
		m.RouteAuthorityEpoch == r.AuthoritySource.NativeEpoch && m.RouteAuthorityRuleRevision == r.AuthoritySource.RuleRevision && m.RouteAuthorityProxyRevision == r.AuthoritySource.ProxyRevision &&
		m.RouteRuleSpace == r.RuleSpace && m.RouteRuleIndex == r.RuleIndex && m.RouteRuleIndexKnown == r.RuleIndexKnown &&
		m.RouteMatchedAdapter == r.MatchedAdapter && m.RouteMatchedAdapterKind == r.MatchedAdapterKind && m.RouteMatchedAdapterDisposition == r.MatchedAdapterDisposition
}

// The supplied install capability is additionally wrapped in the tunnel's
// actual flow receipt. Metadata.Clone/Pure may keep this capability for the
// same immutable target, but changing labels or borrowing it for another flow
// cannot turn it into an authority grant, even with a permissive implementer.
type routeFixedCapturedAdmission struct {
	admission                                                                             C.FixedRouteAdmission
	target                                                                                C.RouteTargetIdentity
	port                                                                                  uint16
	network                                                                               C.NetWork
	kind, mode, fingerprint, original, matched, matchedKind, disposition                  string
	space                                                                                 string
	index                                                                                 uint32
	indexKnown                                                                            bool
	nativeEpoch                                                                           uint64
	ruleRevision, proxyRevision, record, collection, operation, catalog, owner, candidate string
	generation                                                                            uint64
	deadline                                                                              int64
}

func captureFixedRouteAdmission(m *C.Metadata, admission C.FixedRouteAdmission) C.FixedRouteAdmission {
	return &routeFixedCapturedAdmission{admission: admission, target: m.RouteTargetIdentity(), port: m.DstPort, network: m.NetWork,
		kind: m.RouteResolutionKind, mode: m.RouteResolutionMode, fingerprint: m.RouteRuleFingerprint, original: m.RouteOriginalAdapter,
		matched: m.RouteMatchedAdapter, matchedKind: m.RouteMatchedAdapterKind, disposition: m.RouteMatchedAdapterDisposition,
		space: m.RouteRuleSpace, index: m.RouteRuleIndex, indexKnown: m.RouteRuleIndexKnown, nativeEpoch: m.RouteAuthorityEpoch,
		ruleRevision: m.RouteAuthorityRuleRevision, proxyRevision: m.RouteAuthorityProxyRevision, record: m.RouteFixedRecordID,
		collection: m.RouteFixedExecutionIdentitySHA256, operation: m.RouteFixedOperationIdentitySHA256, catalog: m.RouteCatalogIdentitySHA256,
		owner: m.RouteOwnerEpoch, candidate: m.RoutePlanRecommendedAdapter, generation: m.RoutePlanGeneration, deadline: m.RoutePlanValidUntilUnixMS}
}

func (a *routeFixedCapturedAdmission) matches(m *C.Metadata) bool {
	return a != nil && m != nil && m.RouteSelectionKind == "fixed_rule" && m.RoutePlanEnforced && m.RoutePlanSourceBound &&
		m.RouteTargetIdentity() == a.target && m.DstPort == a.port && m.NetWork == a.network &&
		m.RouteResolutionKind == a.kind && m.RouteResolutionMode == a.mode && m.RouteRuleFingerprint == a.fingerprint &&
		m.RouteOriginalAdapter == a.original && m.RouteMatchedAdapter == a.matched && m.RouteMatchedAdapterKind == a.matchedKind && m.RouteMatchedAdapterDisposition == a.disposition &&
		m.RouteRuleSpace == a.space && m.RouteRuleIndex == a.index && m.RouteRuleIndexKnown == a.indexKnown &&
		m.RouteAuthorityEpoch == a.nativeEpoch && m.RouteAuthorityRuleRevision == a.ruleRevision && m.RouteAuthorityProxyRevision == a.proxyRevision &&
		m.RouteFixedRecordID == a.record && m.RouteFixedExecutionIdentitySHA256 == a.collection && m.RouteFixedOperationIdentitySHA256 == a.operation &&
		m.RouteCatalogIdentitySHA256 == a.catalog && m.RouteOwnerEpoch == a.owner && m.RoutePlanIdentity == a.operation &&
		m.RoutePlanRecommendedAdapter == a.candidate && m.RoutePlanGeneration == a.generation && m.RoutePlanValidUntilUnixMS == a.deadline &&
		m.RouteTemplateIdentitySHA256 == "" && m.RouteTargetScopeIdentity == "" && m.RouteTargetScopeEpoch == 0 && m.RouteTargetEpoch == 0 &&
		m.RouteTemporaryAdmission == nil && m.RouteTemporaryRecordID == "" && m.RouteTemporaryRecordRevision == 0 && m.RouteTemporaryRoutesEpoch == 0 && m.RouteTemporaryExecutionSHA256 == "" &&
		m.RoutePersistentAdmission == nil && m.RoutePersistentRecordID == "" && m.RoutePersistentRecordRevision == 0 && m.RoutePersistentRoutesEpoch == 0 && m.RoutePersistentExecutionSHA256 == "" &&
		m.RouteTransferTrialAdmission == nil && m.RouteTransferPathAdmission == nil && m.RouteTransferTrialIdentitySHA256 == "" &&
		m.RoutePlanSecondaryAdapter == "" && len(m.RoutePlanFallbackAdapters) == 0 && m.RoutePlanHedgeDelayMS == 0
}

func (a *routeFixedCapturedAdmission) Allows(m *C.Metadata, candidate string) bool {
	return a.matches(m) && candidate == a.candidate && a.admission != nil && a.admission.Allows(m, candidate)
}

func fixedRouteAdmissionAllows(m *C.Metadata, candidate string) (allowed bool) {
	defer func() {
		if recover() != nil {
			allowed = false
		}
	}()
	if m == nil || m.RouteSelectionKind != "fixed_rule" {
		return false
	}
	a, ok := m.RouteFixedAdmission.(*routeFixedCapturedAdmission)
	return ok && a.Allows(m, candidate)
}
