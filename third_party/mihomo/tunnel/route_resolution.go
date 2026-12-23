package tunnel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
)

const RouteResolutionSchemaVersion uint32 = 1

type RouteResolutionKind string

const (
	RouteResolutionConcreteRule    RouteResolutionKind = "concrete_rule"
	RouteResolutionProfileFallback RouteResolutionKind = "profile_fallback"
	RouteResolutionUnmatched       RouteResolutionKind = "unmatched"
	RouteResolutionEngineMode      RouteResolutionKind = "engine_mode"
	RouteResolutionSpecialProxy    RouteResolutionKind = "special_proxy"
)

// RouteResolution is immutable evidence produced after Mihomo has performed
// its real rule match and before the caller starts the outbound dial. It omits
// the raw rule payload; RuleFingerprint binds that payload and the selected
// adapter without exposing it to the observer.
type RouteResolution struct {
	AuthoritySource           ruleauthority.Source `json:"authority_source"`
	RuleSpace                 string               `json:"rule_space,omitempty"`
	RuleIndex                 uint32               `json:"rule_index,omitempty"`
	RuleIndexKnown            bool                 `json:"rule_index_known,omitempty"`
	MatchedAdapter            string               `json:"matched_adapter,omitempty"`
	MatchedAdapterKind        string               `json:"matched_adapter_kind,omitempty"`
	MatchedAdapterDisposition string               `json:"matched_adapter_disposition,omitempty"`
	HostSource                string               `json:"host_source,omitempty"`
	HostConfidence            string               `json:"host_confidence,omitempty"`
	DNSValidUntilUnixMS       int64                `json:"dns_valid_until_unix_ms,omitempty"`
	OriginalDestinationIP     string               `json:"original_destination_ip,omitempty"`
	DestinationIsFakeIP       bool                 `json:"destination_is_fake_ip,omitempty"`
	DestinationIP             string               `json:"destination_ip,omitempty"`
	DestinationPort           uint16               `json:"destination_port"`
	Host                      string               `json:"host,omitempty"`
	Kind                      RouteResolutionKind  `json:"kind"`
	Mode                      string               `json:"mode"`
	Network                   string               `json:"network"`
	OriginalAdapter           string               `json:"original_adapter"`
	RuleFingerprint           string               `json:"rule_fingerprint"`
	RuleType                  string               `json:"rule_type,omitempty"`
	RuleProviderName          string               `json:"rule_provider_name,omitempty"`
	SchemaVersion             uint32               `json:"schema_version"`
	// A literal/JSON receipt never carries this process-local matching capability.
	// It exists only during the actual resolveMetadata selector invocation.
	nativeRuleContext                                             *routeNativeRuleContext
	terminalCNAME, terminalCaptureID, literalOrigin, targetFamily string
}

// SpeedPriorDestination returns the private resolution snapshot. A literal
// origin is admitted only when ordinary dialing actually addresses that IP.
func (r RouteResolution) SpeedPriorDestination(dnsContextID string) (terminalCNAME, literalOrigin, family string) {
	if r.terminalCaptureID != "" && r.terminalCNAME != "" && r.DNSValidUntilUnixMS > time.Now().UnixMilli() {
		current := resolver.DNSMappingSource(context.Background())
		if current.CaptureID == r.terminalCaptureID && current.DNSContextID == dnsContextID {
			terminalCNAME = r.terminalCNAME
		}
	}
	return terminalCNAME, r.literalOrigin, r.targetFamily
}

// Validation belongs to the one synchronous selector/apply occurrence. It
// never becomes a dial, association, established-flow, or observation context.
func (r RouteResolution) ScopedValidationContext() context.Context {
	if r.nativeRuleContext == nil {
		return nil
	}
	return r.nativeRuleContext.validation
}

// ScopedUDPAssociationLane identifies a live match for a target-bound UDP
// association. Native source-key NAT matches cannot select a scoped actor.
func (r RouteResolution) ScopedUDPAssociationLane() bool {
	m := r.nativeRuleContext
	return r.Network == C.UDP.String() && m != nil && m.active.Load() && m.udpAssociation
}

type routeNativeRuleContext struct {
	validation     context.Context
	active         atomic.Bool
	inMatch        atomic.Bool
	lastMatch      atomic.Pointer[routeNativeRuleMatch]
	resolution     RouteResolution
	metadata       *C.Metadata
	original       C.Proxy
	target         C.RouteTargetIdentity
	port           uint16
	network        C.NetWork
	udpAssociation bool
	helper         C.RuleMatchHelper
}

type routeNativeRuleMatch struct{ adapter string }

// MatchNativeRule evaluates an independently admitted operation with Mihomo's
// own rule implementation and the same helper used by the real original match.
// It grants no routing permission. Observer receipts, reconstructed values and
// retained contexts after the synchronous selector returns cannot use it.
func (r RouteResolution) MatchNativeRule(rule C.Rule) (matched bool, adapter string, valid bool) {
	ctx := r.nativeRuleContext
	defer func() {
		if recover() != nil {
			matched, adapter, valid = false, "", false
			if ctx != nil {
				ctx.lastMatch.Store(nil)
			}
		}
	}()
	plain := r
	plain.nativeRuleContext = nil
	if ctx == nil || rule == nil || ctx.metadata == nil || !ctx.active.Load() || plain != ctx.resolution || !ctx.matchesMetadata() || routeCatalogDialLocalDestination(ctx.metadata) ||
		r.MatchedAdapterDisposition != "route" || !catalogProxyRoutable(ctx.original, ctx.metadata) ||
		r.Mode != Rule.String() || (r.Kind != RouteResolutionConcreteRule &&
		r.Kind != RouteResolutionProfileFallback && r.Kind != RouteResolutionUnmatched) ||
		!ruleauthority.IsCurrent(r.AuthoritySource) {
		return false, "", false
	}
	// A helper operates on the actual flow, not on concurrent synthetic copies.
	if !ctx.inMatch.CompareAndSwap(false, true) {
		return false, "", false
	}
	defer ctx.inMatch.Store(false)
	ctx.lastMatch.Store(nil)
	defer func() {
		if recover() != nil || !ctx.active.Load() || !ctx.matchesMetadata() || !ruleauthority.IsCurrent(r.AuthoritySource) || routeCatalogDialLocalDestination(ctx.metadata) || !catalogProxyRoutable(ctx.original, ctx.metadata) {
			matched, adapter, valid = false, "", false
		} else if valid && matched {
			ctx.lastMatch.Store(&routeNativeRuleMatch{adapter: adapter})
		}
	}()
	matched, adapter = rule.Match(ctx.metadata, ctx.helper)
	if ctx.helper.SkipOwnerRule != nil && ctx.helper.SkipOwnerRule() {
		return false, "", true
	}
	if ctx.helper.OwnerLookupError != nil && ctx.helper.OwnerLookupError() != nil {
		return false, "", false
	}
	return matched, adapter, true
}

func applyRouteResolutionSelectionWithNativeRules(metadata *C.Metadata, original C.Proxy, resolution RouteResolution, helper C.RuleMatchHelper) C.Proxy {
	return applyRouteResolutionSelectionWithNativeRulesContext(context.Background(), metadata, original, resolution, helper)
}

func applyRouteResolutionSelectionWithNativeRulesContext(parent context.Context, metadata *C.Metadata, original C.Proxy, resolution RouteResolution, helper C.RuleMatchHelper) C.Proxy {
	if resolution.nativeRuleContext != nil || metadata == nil {
		return original
	}
	if parent == nil || parent.Err() != nil {
		return original
	}
	validation, cancelValidation := context.WithTimeout(parent, MaxRouteScopedValidationDuration)
	defer cancelValidation() // Only this Native caller owns validation lifetime.
	ctx := &routeNativeRuleContext{validation: validation, resolution: resolution, metadata: metadata, original: original, helper: helper,
		target: metadata.RouteTargetIdentity(), port: metadata.DstPort, network: metadata.NetWork}
	ctx.udpAssociation, _ = parent.Value(routeScopedUDPSelectionContextKey{}).(bool)
	ctx.active.Store(true)
	resolution.nativeRuleContext = ctx
	defer ctx.active.Store(false)
	return applyRouteResolutionSelection(metadata, original, resolution)
}

// RouteResolutionObserver must return immediately and must not perform disk,
// network, platform-channel, or blocking work. A panic is contained so an
// optional observation consumer can never break Mihomo's original route.
type RouteResolutionObserver func(RouteResolution)

type RouteResolutionSelection struct {
	// Process-local independent lane; cannot be reconstructed from JSON or names.
	ScopedExecution              *RouteScopedSelection
	FixedRecordID                string
	FixedExecutionIdentitySHA256 string
	FixedOperationIdentitySHA256 string
	FixedAdmission               C.FixedRouteAdmission
	TransferPathAdmission        C.TransferPathAdmission
	TransferTrialAdmission       C.TransferTrialAdmission
	PersistentRecordID           string
	PersistentRecordRevision     uint64
	PersistentExecutionSHA256    string
	PersistentRoutesEpoch        uint64
	PersistentAdmission          C.PersistentRouteAdmission
	SelectionKind                string
	TemporaryRecordID            string
	TemporaryRecordRevision      uint64
	TemporaryExecutionSHA256     string
	TemporaryRoutesEpoch         uint64
	TemporaryAdmission           C.TemporaryRouteAdmission
	ValidUntilUnixMS             int64
	CatalogIdentitySHA256        string
	TemplateIdentitySHA256       string
	RuleSpace                    string
	RuleIndex                    uint32
	RuleIndexKnown               bool
	NativeEpoch                  uint64
	RuleRevision                 string
	ProxyRevision                string
	// DiagnosticReason only explains this selection; it grants no authority.
	DiagnosticReason    string
	DiagnosticStage     string // Last observed check, not a capability or timing attribution.
	OwnerEpoch          string
	TargetScopeIdentity string
	TargetScopeEpoch    uint64
	TargetEpoch         uint64
	Adapter             string
	Enforce             bool
	FallbackAdapters    []string
	HedgeDelayMS        uint32
	PlanIdentitySHA256  string
	SecondaryAdapter    string
	SnapshotGeneration  uint64
}

type RouteResolutionSelector func(RouteResolution) RouteResolutionSelection

type routeResolutionObserverHolder struct {
	observe RouteResolutionObserver
}

type routeResolutionSelectorHolder struct {
	selectRoute RouteResolutionSelector
}

var installedRouteResolutionObserver atomic.Pointer[routeResolutionObserverHolder]
var installedRouteResolutionSelector atomic.Pointer[routeResolutionSelectorHolder]

func SetRouteResolutionObserver(observer RouteResolutionObserver) {
	if observer == nil {
		ClearRouteResolutionObserver()
		return
	}
	installedRouteResolutionObserver.Store(&routeResolutionObserverHolder{observe: observer})
}

func ClearRouteResolutionObserver() {
	installedRouteResolutionObserver.Store(nil)
}

func SetRouteResolutionSelector(selector RouteResolutionSelector) {
	if selector == nil {
		ClearRouteResolutionSelector()
		return
	}
	installedRouteResolutionSelector.Store(&routeResolutionSelectorHolder{selectRoute: selector})
}

func ClearRouteResolutionSelector() {
	installedRouteResolutionSelector.Store(nil)
}

func publishRouteResolution(
	metadata *C.Metadata,
	originalAdapter string,
	rule C.Rule,
	currentMode TunnelMode,
	specialProxy string,
) RouteResolution {
	resolution := newRouteResolution(metadata, originalAdapter, rule, currentMode, specialProxy)
	if metadata != nil {
		metadata.RouteResolutionKind = string(resolution.Kind)
		metadata.RouteResolutionMode = resolution.Mode
		metadata.RouteOriginalAdapter = resolution.OriginalAdapter
		metadata.RouteRuleFingerprint = resolution.RuleFingerprint
		// The later dial observer must see the same inbound provenance as the
		// selector, including explicit domains with no resolver mapping.
		metadata.RouteTargetHostSource = resolution.HostSource
		metadata.RouteTargetHostConfidence = resolution.HostConfidence
	}
	holder := installedRouteResolutionObserver.Load()
	if holder == nil || holder.observe == nil {
		return resolution
	}
	func() {
		defer func() {
			_ = recover()
		}()
		observed := resolution
		observed.nativeRuleContext = nil
		holder.observe(observed)
	}()
	return resolution
}

// These are process-local counts of selection returns, never dial or
// application results. No observer, per-packet sampling or timer is needed.
type scopedDecisionCounts struct {
	applied, planExpired, applyExpired, declined atomic.Int64
}

var scopedDecisions scopedDecisionCounts

func ScopedDecisionCounts() (applied, planExpired, applyExpired, declined int64) {
	return scopedDecisions.applied.Load(), scopedDecisions.planExpired.Load(),
		scopedDecisions.applyExpired.Load(), scopedDecisions.declined.Load()
}

// A timer notification can be delayed. Count a late refusal at its original
// occurrence deadline, separately from an on-time guard rejection. A late
// return does not prove which check originally declined the selection.
func (c *scopedDecisionCounts) rejected(original context.Context) {
	if original != nil {
		if deadline, ok := original.Deadline(); ok && !time.Now().Before(deadline) {
			c.applyExpired.Add(1)
			return
		}
	}
	c.declined.Add(1)
}

func applyRouteResolutionSelection(
	metadata *C.Metadata,
	original C.Proxy,
	resolution RouteResolution,
) (selectedProxy C.Proxy) {
	var selection RouteResolutionSelection
	diagnosticReason := "selection_unavailable"
	applyStage := ""
	var applyTiming routeScopedApplyTiming
	observer := installedSelectionDiagnosticObserver.Load()
	observerEnabled := observer != nil && observer.observe != nil && !observer.retired.Load()
	var diagnosticStarted time.Time
	if observerEnabled {
		diagnosticStarted = time.Now()
	}
	if observerEnabled || routeSelectionDiagnosticsEnabled() {
		defer func() {
			// Optional diagnostics must not change the selected route.
			defer func() { _ = recover() }()
			observer.publishWithApplyTiming(metadata, resolution, selection, diagnosticReason, applyStage, selectedProxy, original, diagnosticStarted, &applyTiming)
			logRouteSelectionDiagnostic(metadata, resolution, selection, diagnosticReason, selectedProxy)
		}()
	}
	if original == nil {
		diagnosticReason = "original_adapter_missing"
		return nil
	}
	holder := installedRouteResolutionSelector.Load()
	if holder == nil || holder.selectRoute == nil {
		diagnosticReason = "selector_missing"
		return original
	}
	selection = func() (selected RouteResolutionSelection) {
		if resolution.nativeRuleContext != nil {
			// The matching capability ends at the synchronous selector boundary,
			// before any returned admission or publication callbacks run.
			defer resolution.nativeRuleContext.active.Store(false)
		}
		defer func() {
			if recover() != nil {
				selected = RouteResolutionSelection{DiagnosticReason: "selector_panic"}
			}
		}()
		return holder.selectRoute(resolution)
	}()
	if selection.ScopedExecution != nil {
		// A failed apply owns cleanup only for this exact match. An unrelated
		// or replayed selection cannot release another occurrence's decision.
		s := selection.ScopedExecution
		if s.occurrence != nil && s.occurrence == resolution.nativeRuleContext && s.occurrence.metadata == metadata {
			defer func() {
				if selectedProxy != s.actor {
					s.actor.discardUnstartedSelection()
				}
			}()
		}
		if selection.Adapter != "" || selection.SecondaryAdapter != "" || len(selection.FallbackAdapters) != 0 || selection.HedgeDelayMS != 0 ||
			selection.SelectionKind != "" || selection.Enforce || selection.FixedAdmission != nil || selection.PersistentAdmission != nil ||
			selection.TemporaryAdmission != nil || selection.TransferPathAdmission != nil || selection.TransferTrialAdmission != nil ||
			selection.CatalogIdentitySHA256 != "" || selection.TemplateIdentitySHA256 != "" || selection.PlanIdentitySHA256 != "" ||
			selection.TargetScopeIdentity != "" || selection.NativeEpoch != 0 || selection.OwnerEpoch != "" || selection.SnapshotGeneration != 0 {
			diagnosticReason = "scoped_selection_mixed_lane"
			return original
		}
		var actor *routeScopedProxy
		if observerEnabled {
			actor = selection.ScopedExecution.applyWithTiming(metadata, original, resolution, &applyStage, &applyTiming)
		} else {
			actor = selection.ScopedExecution.apply(metadata, original, resolution)
		}
		if actor != nil {
			diagnosticReason = "scoped_single_primary_selected"
			scopedDecisions.applied.Add(1)
			return actor
		}
		diagnosticReason = "scoped_selection_declined"
		scopedDecisions.rejected(resolution.ScopedValidationContext())
		return original
	}
	if selection.DiagnosticReason == "scoped_budget_exhausted" {
		scopedDecisions.planExpired.Add(1)
	}
	// Validate the final route at publication, after looking up every candidate.
	// A group may select a control/reject adapter or its source may change while
	// the selector is running. Such a selection cannot authorize another exit.
	defer func() {
		if (selection.CatalogIdentitySHA256 == "" && selection.NativeEpoch == 0) || !selection.Enforce {
			return
		}
		if !catalogSelectionStillRoutable(metadata, original, selectedProxy, selection) {
			selectedProxy = original
			diagnosticReason = "selection_catalog_changed_before_apply"
			clearRouteSelectionMetadata(metadata)
		}
	}()
	if selection.Adapter == "" || selection.Adapter != strings.TrimSpace(selection.Adapter) ||
		selection.SnapshotGeneration == 0 ||
		!validRoutePlanSelectionSHA256(selection.PlanIdentitySHA256) {
		diagnosticReason = "selection_identity_invalid"
		if selection.Adapter == "" && selection.DiagnosticReason != "" {
			diagnosticReason = selection.DiagnosticReason
		}
		return original
	}
	if selection.TargetScopeIdentity != "" || selection.TargetScopeEpoch != 0 || selection.TargetEpoch != 0 {
		if !validRoutePlanSelectionSHA256(selection.TargetScopeIdentity) || selection.TargetScopeEpoch == 0 {
			diagnosticReason = "selection_scope_invalid"
			return original
		}
	}
	if !validRouteOperationSelection(selection) {
		diagnosticReason = "selection_temporary_identity_invalid"
		return original
	}
	if selection.CatalogIdentitySHA256 != "" || selection.TemplateIdentitySHA256 != "" {
		if !validRoutePlanSelectionSHA256(selection.CatalogIdentitySHA256) ||
			!isTargetDirectiveKind(selection.SelectionKind) && selection.SelectionKind != "fixed_rule" && !validRoutePlanSelectionSHA256(selection.TemplateIdentitySHA256) ||
			!selectionSourceMatchesResolution(selection, resolution) {
			diagnosticReason = "selection_catalog_source_invalid"
			return original
		}
	}
	if selection.NativeEpoch != 0 && !selectionSourceMatchesResolution(selection, resolution) {
		diagnosticReason = "selection_execution_source_invalid"
		return original
	}
	if metadata != nil {
		metadata.RouteFixedRecordID = selection.FixedRecordID
		metadata.RouteFixedExecutionIdentitySHA256 = selection.FixedExecutionIdentitySHA256
		metadata.RouteFixedOperationIdentitySHA256 = selection.FixedOperationIdentitySHA256
		metadata.RouteFixedAdmission = selection.FixedAdmission
		metadata.RoutePersistentRecordID = selection.PersistentRecordID
		metadata.RoutePersistentRecordRevision = selection.PersistentRecordRevision
		metadata.RoutePersistentExecutionSHA256 = selection.PersistentExecutionSHA256
		metadata.RoutePersistentRoutesEpoch = selection.PersistentRoutesEpoch
		metadata.RoutePersistentAdmission = selection.PersistentAdmission
		metadata.RouteTransferTrialAdmission = selection.TransferTrialAdmission
		metadata.RouteTransferPathAdmission = selection.TransferPathAdmission
		metadata.RouteSelectionKind = selection.SelectionKind
		metadata.RouteTemporaryRecordID = selection.TemporaryRecordID
		metadata.RouteTemporaryRecordRevision = selection.TemporaryRecordRevision
		metadata.RouteTemporaryExecutionSHA256 = selection.TemporaryExecutionSHA256
		metadata.RouteTemporaryRoutesEpoch = selection.TemporaryRoutesEpoch
		metadata.RouteTemporaryAdmission = selection.TemporaryAdmission
		metadata.RouteCatalogIdentitySHA256 = selection.CatalogIdentitySHA256
		metadata.RouteTemplateIdentitySHA256 = selection.TemplateIdentitySHA256
		metadata.RoutePlanValidUntilUnixMS = selection.ValidUntilUnixMS
		metadata.RoutePlanEnforced = selection.Enforce
		metadata.RoutePlanSourceBound = selection.NativeEpoch != 0
		metadata.RoutePlanRecommendedAdapter = selection.Adapter
		metadata.RouteOwnerEpoch = selection.OwnerEpoch
		metadata.RoutePlanIdentity = selection.PlanIdentitySHA256
		metadata.RoutePlanGeneration = selection.SnapshotGeneration
		metadata.RouteTargetScopeIdentity = selection.TargetScopeIdentity
		metadata.RouteTargetScopeEpoch = selection.TargetScopeEpoch
		metadata.RouteTargetEpoch = selection.TargetEpoch
		if selection.SelectionKind == "fixed_rule" {
			metadata.RouteFixedAdmission = captureFixedRouteAdmission(metadata, selection.FixedAdmission)
		}
	}
	if !selection.Enforce {
		diagnosticReason = "observe_only"
		return original
	}
	primary := original
	if selection.Adapter != original.Name() {
		configMux.RLock()
		candidate, exists := proxies[selection.Adapter]
		configMux.RUnlock()
		if !exists || candidate == nil {
			diagnosticReason = "primary_adapter_missing"
			return original
		}
		if metadata != nil && metadata.NetWork == C.UDP && !candidate.SupportUDP() {
			diagnosticReason = "primary_udp_unsupported"
			return original
		}
		primary = candidate
		if metadata != nil {
			metadata.RoutePlanApplied = true
		}
	}
	diagnosticReason = "primary_selected"
	if metadata == nil || metadata.NetWork != C.TCP || metadata.Type == C.INNER ||
		selection.SecondaryAdapter == "" ||
		selection.SecondaryAdapter != strings.TrimSpace(selection.SecondaryAdapter) ||
		selection.SecondaryAdapter == primary.Name() ||
		selection.HedgeDelayMS < 50 || selection.HedgeDelayMS > 2_000 {
		return primary
	}
	configMux.RLock()
	secondary, exists := proxies[selection.SecondaryAdapter]
	configMux.RUnlock()
	if !exists || secondary == nil {
		diagnosticReason = "secondary_adapter_missing"
		return primary
	}
	metadata.RoutePlanSecondaryAdapter = selection.SecondaryAdapter
	metadata.RoutePlanHedgeDelayMS = selection.HedgeDelayMS
	seen := map[string]struct{}{primary.Name(): {}, selection.SecondaryAdapter: {}}
	fallbackCapacity := len(selection.FallbackAdapters)
	if fallbackCapacity > 6 {
		fallbackCapacity = 6
	}
	fallbacks := make([]string, 0, fallbackCapacity)
	for _, name := range selection.FallbackAdapters {
		if len(fallbacks) == 6 || name == "" || name != strings.TrimSpace(name) {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		configMux.RLock()
		fallback := proxies[name]
		configMux.RUnlock()
		if fallback == nil {
			continue
		}
		seen[name] = struct{}{}
		fallbacks = append(fallbacks, name)
	}
	metadata.RoutePlanFallbackAdapters = fallbacks
	diagnosticReason = "primary_and_secondary_selected"
	return primary
}

func catalogSelectionStillRoutable(metadata *C.Metadata, original, primary C.Proxy, selection RouteResolutionSelection) (allowed bool) {
	defer func() {
		if recover() != nil {
			allowed = false
		}
	}()
	if metadata == nil || selection.ValidUntilUnixMS <= time.Now().UnixMilli() || selection.SelectionKind == "fixed_rule" && routeCatalogDialLocalDestination(metadata) || !catalogProxyRoutable(original, metadata) || !catalogProxyRoutable(primary, metadata) {
		return false
	}
	if isTargetDirectiveKind(selection.SelectionKind) && !targetRouteAdmissionAllows(metadata, primary.Name()) {
		return false
	}
	if selection.SelectionKind == "fixed_rule" && !fixedRouteAdmissionAllows(metadata, primary.Name()) {
		return false
	}
	names := append([]string(nil), metadata.RoutePlanFallbackAdapters...)
	if metadata.RoutePlanSecondaryAdapter != "" {
		names = append(names, metadata.RoutePlanSecondaryAdapter)
	}
	for _, name := range names {
		configMux.RLock()
		proxy := proxies[name]
		configMux.RUnlock()
		if !catalogProxyRoutable(proxy, metadata) {
			return false
		}
	}
	return ruleauthority.IsCurrent(ruleauthority.Source{NativeEpoch: selection.NativeEpoch,
		RuleRevision: selection.RuleRevision, ProxyRevision: selection.ProxyRevision})
}

func catalogProxyRoutable(proxy C.Proxy, metadata *C.Metadata) bool {
	for depth := 0; proxy != nil && depth < 64; depth++ {
		if routeAuthorityAdapterDisposition(proxy.Type()) != "route" {
			return false
		}
		next := proxy.Unwrap(metadata, false)
		if next == nil {
			return !routeAuthorityIsGroup(proxy.Type())
		}
		proxy = next
	}
	return false
}

func validRoutePlanSelectionSHA256(value string) bool {
	return routeNativeHash(value)
}

func newRouteResolution(
	metadata *C.Metadata,
	originalAdapter string,
	rule C.Rule,
	currentMode TunnelMode,
	specialProxy string,
) RouteResolution {
	kind := RouteResolutionUnmatched
	ruleType := ""
	rulePayload := ""
	ruleAdapter := ""
	ruleProviderName := ""
	switch {
	case specialProxy != "":
		kind = RouteResolutionSpecialProxy
	case currentMode == Direct || currentMode == Global:
		kind = RouteResolutionEngineMode
	case rule != nil && rule.RuleType() == C.MATCH:
		kind = RouteResolutionProfileFallback
	case rule != nil:
		kind = RouteResolutionConcreteRule
	}
	if rule != nil {
		ruleType = rule.RuleType().String()
		rulePayload = rule.Payload()
		ruleAdapter = rule.Adapter()
		// Only the directly matched RULE-SET names one provider. Logical
		// rules expose dependency unions, which cannot identify a matched
		// inner provider or its revision. Unsafe labels remain unknown;
		// do not expose URLs, paths or credential assignments in diagnostics.
		// Retain no current catalog lookup.
		if rule.RuleType() == C.RuleSet {
			if names := rule.ProviderNames(); len(names) == 1 && len(names[0]) <= 256 &&
				routeNativeText(names[0], false) && names[0] == strings.TrimSpace(names[0]) &&
				names[0] != "." && names[0] != ".." && !strings.ContainsAny(names[0], ":/\\@?#%&=") {
				ruleProviderName = names[0]
			}
		}
	}
	host := ""
	network := "invalid"
	destinationIP := ""
	destinationPort := uint16(0)
	if metadata != nil {
		host = metadata.RuleHost()
		network = metadata.NetWork.String()
		destinationPort = metadata.DstPort
		if metadata.DstIP.IsValid() {
			destinationIP = metadata.DstIP.Unmap().String()
		}
	}
	fingerprint := routeResolutionFingerprint(
		string(kind),
		currentMode.String(),
		ruleType,
		rulePayload,
		ruleAdapter,
		originalAdapter,
		specialProxy,
	)
	resolution := RouteResolution{
		DestinationIP:    destinationIP,
		DestinationPort:  destinationPort,
		Host:             host,
		Kind:             kind,
		Mode:             currentMode.String(),
		Network:          network,
		OriginalAdapter:  originalAdapter,
		RuleFingerprint:  fingerprint,
		RuleType:         ruleType,
		RuleProviderName: ruleProviderName,
		SchemaVersion:    RouteResolutionSchemaVersion,
	}
	if metadata != nil {
		resolution.AuthoritySource = ruleauthority.Source{NativeEpoch: metadata.RouteAuthorityEpoch,
			RuleRevision: metadata.RouteAuthorityRuleRevision, ProxyRevision: metadata.RouteAuthorityProxyRevision}
		resolution.RuleSpace, resolution.RuleIndex, resolution.RuleIndexKnown = metadata.RouteRuleSpace, metadata.RouteRuleIndex, metadata.RouteRuleIndexKnown
		resolution.MatchedAdapter, resolution.MatchedAdapterKind = metadata.RouteMatchedAdapter, metadata.RouteMatchedAdapterKind
		resolution.MatchedAdapterDisposition = metadata.RouteMatchedAdapterDisposition
		resolution.HostSource = metadata.RouteTargetHostSource
		resolution.HostConfidence = metadata.RouteTargetHostConfidence
		resolution.DNSValidUntilUnixMS = metadata.RouteTargetDNSValidUntilUnixMS
		resolution.OriginalDestinationIP = metadata.RouteTargetOriginalIP
		resolution.DestinationIsFakeIP = metadata.RouteTargetDestinationIsFakeIP
		if ip, err := netip.ParseAddr(metadata.RouteTargetOriginalIP); err == nil {
			if ip.Unmap().Is4() {
				resolution.targetFamily = "ipv4"
			} else {
				resolution.targetFamily = "ipv6"
			}
		}
		if !resolution.DestinationIsFakeIP && resolution.HostSource == "dns" && resolution.HostConfidence == "corroborated" &&
			sameRouteTargetHost(host, metadata.Host) && resolution.DNSValidUntilUnixMS > 0 {
			resolution.terminalCNAME, resolution.terminalCaptureID = metadata.RouteTargetTerminalCNAME, metadata.RouteTargetTerminalCaptureID
		}
		if !resolution.DestinationIsFakeIP && destinationIP != "" && destinationIP == resolution.OriginalDestinationIP && metadata.Pure().Host == "" &&
			(host == "" || resolution.HostSource == "dns" && resolution.HostConfidence == "corroborated" && sameRouteTargetHost(host, metadata.Host)) {
			resolution.literalOrigin = destinationIP
		}
		// Explicit host metadata has no resolver mapping to expire. Mapped
		// names require the provenance recorded by the resolver owner.
		if resolution.HostSource == "" && metadata.DNSMode == C.DNSNormal && host != "" {
			resolution.HostSource = "explicit"
			resolution.HostConfidence = "observed"
		}
	}
	return resolution
}

func routeResolutionFingerprint(parts ...string) string {
	digest := sha256.New()
	for _, part := range parts {
		_, _ = digest.Write([]byte(part))
		_, _ = digest.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(digest.Sum(nil))
}
