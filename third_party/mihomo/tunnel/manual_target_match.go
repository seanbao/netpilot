package tunnel

import (
	"context"
	"errors"
	"maps"
	"reflect"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

var (
	ErrManualTargetUnsupported = errors.New("manual target rule context is unsupported")
	ErrManualTargetRejected    = errors.New("manual target is rejected by its actual rule")
	ErrManualTargetUnmatched   = errors.New("manual target has no explicit matched rule")
)

// ManualTargetMatch contains a real rule match for a diagnostic with no source
// app, UID or inbound identity. It publishes no route/attempt observation and
// grants no alternative-path permission; the mobile caller must join the exact
// fingerprint to its current installed candidate scope before taking adapters.
type ManualTargetMatch struct {
	Resolution RouteResolution
	metadata   *C.Metadata
	rules      []C.Rule
	mode       TunnelMode
	original   C.Proxy
	authority  ruleauthority.Token
}

// MatchManualTarget supports destination-only rules and parsed boolean rules
// whose every predicate is supported. Encountering an
// earlier rule which needs unavailable context is a denial, never permission to
// skip it and borrow the later MATCH scope. No implicit DIRECT or rematch dial
// is performed. resolve must be a bounded, configured lookup supplied by the
// native owner; Match calls it only if the actual rule requests resolution.
func MatchManualTarget(ctx context.Context, metadata *C.Metadata, resolve func() error) (*ManualTargetMatch, error) {
	if ctx == nil || metadata == nil || (metadata.NetWork != C.TCP && metadata.NetWork != C.UDP) || metadata.DstPort == 0 ||
		metadata.Type != C.INNER || metadata.SrcIP.IsValid() || metadata.SrcPort != 0 ||
		metadata.Uid != 0 || metadata.Process != "" || metadata.ProcessPath != "" ||
		metadata.SpecialProxy != "" || metadata.SpecialRules != "" || metadata.InName != "" {
		return nil, ErrManualTargetUnsupported
	}
	clearMatchedRuleAuthority(metadata)
	authority := ruleauthority.Read()
	configMux.RLock()
	snapshotMode := mode.Load()
	snapshotRules := append([]C.Rule(nil), rules...)
	snapshotProxies := maps.Clone(proxies)
	snapshotProviders := maps.Clone(ruleProviders)
	configMux.RUnlock()
	if snapshotMode != Rule {
		return nil, ErrManualTargetUnsupported
	}
	var resolutionErr error
	resolved := metadata.Resolved()
	helper := C.RuleMatchHelper{ResolveIP: func() {
		if !resolved && resolutionErr == nil {
			resolved = true
			if resolve == nil {
				resolutionErr = ErrManualTargetUnsupported
			} else {
				resolutionErr = resolve()
			}
		}
	}}
	// Rule objects are retained by this immutable snapshot. Network resolution
	// cannot hold configMux: Stop/configuration replacement must remain usable.
	for index, rule := range snapshotRules {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		budget := 64
		if !ruleauthority.Current(authority) || !manualTargetRuleSupported(rule, snapshotProviders, &budget, 0) {
			return nil, ErrManualTargetUnsupported
		}
		matched, name := rule.Match(metadata, helper)
		if !ruleauthority.Current(authority) {
			return nil, ErrManualTargetUnsupported
		}
		if resolutionErr != nil {
			return nil, resolutionErr
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !matched {
			continue
		}
		proxy := snapshotProxies[name]
		if proxy == nil {
			continue
		} // Same missing-adapter handling as match.
		var matchedAdapter C.ProxyAdapter
		for adapter, depth := C.ProxyAdapter(proxy), 0; adapter != nil; adapter, depth = adapter.Unwrap(metadata, false), depth+1 {
			matchedAdapter = adapter
			if depth >= 16 {
				return nil, ErrManualTargetUnsupported
			}
			switch adapter.Type() {
			case C.Reject, C.RejectDrop:
				return nil, ErrManualTargetRejected
			case C.Pass, C.PassRule, C.Rematch, C.Dns:
				return nil, ErrManualTargetUnsupported
			}
		}
		metadata.RouteRuleSpace, metadata.RouteRuleIndex, metadata.RouteRuleIndexKnown = "main", uint32(index), true
		if matchedAdapter != nil {
			metadata.RouteMatchedAdapter, metadata.RouteMatchedAdapterKind = matchedAdapter.Name(), matchedAdapter.Type().String()
			metadata.RouteMatchedAdapterDisposition = routeAuthorityAdapterDisposition(matchedAdapter.Type())
			if routeAuthorityIsGroup(matchedAdapter.Type()) {
				metadata.RouteMatchedAdapterDisposition = "unknown"
			}
		}
		bindMatchedRuleAuthority(metadata, authority)
		result := &ManualTargetMatch{Resolution: newRouteResolution(metadata, proxy.Name(), rule, snapshotMode, ""),
			metadata: metadata.Clone(), rules: snapshotRules, mode: snapshotMode, original: proxy, authority: authority}
		if !result.Current() {
			return nil, ErrManualTargetUnsupported
		}
		return result, nil
	}
	return nil, ErrManualTargetUnmatched
}

// Inspect actual parsed children/options without reparsing diagnostic Payload
// strings or expanding provider content. A false child cannot hide a later
// UID/process/source predicate through boolean short-circuit evaluation.
func manualTargetRuleSupported(rule C.Rule, providers map[string]P.RuleProvider, budget *int, depth int) bool {
	if rule == nil || budget == nil || *budget <= 0 || depth > 8 {
		return false
	}
	*budget--
	if wrapped, ok := rule.(C.RuleWrapper); ok {
		if !routeNativeConcrete(rule, "github.com/metacubex/mihomo/rules/wrapper", "RuleWrapper") {
			return false
		}
		return manualTargetRuleSupported(wrapped.Unwrap(), providers, budget, depth+1)
	}
	switch rule.RuleType() {
	case C.Domain, C.DomainSuffix, C.DomainKeyword, C.DomainRegex, C.DomainWildcard,
		C.GEOSITE, C.GEOIP, C.IPASN, C.IPCIDR, C.IPSuffix, C.DstPort, C.Network, C.MATCH:
		return true
	case C.RuleSet:
		if !routeNativeConcrete(rule, "github.com/metacubex/mihomo/rules/provider", "RuleSet") {
			return false
		}
		parsed, ok := rule.(C.RuleInspectable)
		if !ok {
			return false
		}
		kind, name, flags, children := parsed.InspectionParts()
		if len(children) != 0 || len(flags) > 1 || kind != "provider" && kind != "opaque" {
			return false
		}
		for _, flag := range flags {
			if flag != "no_resolve" {
				return false // In particular, source_ip needs unavailable identity.
			}
		}
		provider := providers[name]
		if !routeNativeConcrete(provider, "github.com/metacubex/mihomo/rules/provider", "RuleSetProvider", "InlineProvider") ||
			provider.Behavior() != P.Domain && provider.Behavior() != P.IPCIDR || provider.Count() <= 0 {
			return false
		}
		// A real published owner makes replacement and same-object refresh
		// participate in the token checked before/after Match and on each dial.
		owner := ruleauthority.ProviderOwnerOf(provider)
		return owner != nil && owner.Published(ruleauthority.Rules)
	case C.AND, C.OR, C.NOT:
		if !routeNativeConcrete(rule, "github.com/metacubex/mihomo/rules/logic", "Logic") {
			return false
		}
		parsed, ok := rule.(interface {
			RouteNativeInspectionCounts() (int, int, bool)
			RouteNativeInspectionParts() (C.RuleType, string, string, []C.Rule, []C.Rule, bool)
		})
		if !ok {
			return false
		}
		count, referenced, available := parsed.RouteNativeInspectionCounts()
		if !available || referenced != 0 || count < 1 || count > *budget || rule.RuleType() == C.NOT && count != 1 {
			return false
		}
		kind, _, _, children, table, available := parsed.RouteNativeInspectionParts()
		if !available || kind != rule.RuleType() || len(children) != count || len(table) != 0 {
			return false
		}
		for _, child := range children {
			if !manualTargetRuleSupported(child, providers, budget, depth+1) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func comparableSame(left, right any) bool {
	return left != nil && right != nil && reflect.TypeOf(left) == reflect.TypeOf(right) &&
		reflect.TypeOf(left).Comparable() && left == right
}

func (m *ManualTargetMatch) currentLocked() bool {
	if m == nil || !ruleauthority.Current(m.authority) || mode.Load() != m.mode || len(rules) != len(m.rules) || !comparableSame(proxies[m.Resolution.OriginalAdapter], m.original) {
		return false
	}
	for i := range rules {
		if !comparableSame(rules[i], m.rules[i]) {
			return false
		}
	}
	// A selector can change its selected member without replacing the group
	// object or publishing structural rules. The original outlet must remain a
	// routable path even when the diagnostic only requested an alternative.
	return manualAdapterRoutable(m.original, m.metadata)
}

func (m *ManualTargetMatch) Current() bool {
	configMux.RLock()
	defer configMux.RUnlock()
	return m.currentLocked()
}

// Adapter retrieves only an existing adapter after the caller has authorized
// its name. Passing a name to this function alone is not an authorization API.
func (m *ManualTargetMatch) Adapter(name string) (C.Proxy, bool) {
	configMux.RLock()
	defer configMux.RUnlock()
	if !m.currentLocked() {
		return nil, false
	}
	proxy := proxies[name]
	if proxy == nil {
		return nil, false
	}
	return proxy, manualAdapterRoutable(proxy, m.metadata)
}

func manualAdapterRoutable(proxy C.Proxy, metadata *C.Metadata) bool {
	for adapter, depth := C.ProxyAdapter(proxy), 0; adapter != nil; adapter, depth = adapter.Unwrap(metadata, false), depth+1 {
		if depth >= 16 {
			return false
		}
		switch adapter.Type() {
		case C.Reject, C.RejectDrop, C.Pass, C.PassRule, C.Rematch, C.Dns:
			return false
		}
	}
	return true
}

func (m *ManualTargetMatch) Metadata() *C.Metadata { return m.metadata.Clone() }

// InspectUDPFixedRule lets the diagnostic owner evaluate an installed fixed
// instruction with the actual native rule matcher. Its context expires when
// the callback returns and cannot admit a scoped association or resolve DNS.
func (m *ManualTargetMatch) InspectUDPFixedRule(ctx context.Context, inspect func(RouteResolution)) {
	if m == nil || ctx.Err() != nil || m.metadata.NetWork != C.UDP || !m.Current() {
		return
	}
	resolution := m.Resolution
	metadata := m.Metadata()
	metadata.RouteOriginalAdapter, metadata.RouteRuleFingerprint = resolution.OriginalAdapter, resolution.RuleFingerprint
	metadata.RouteResolutionKind, metadata.RouteResolutionMode = string(resolution.Kind), resolution.Mode
	validation, cancel := context.WithTimeout(ctx, MaxRouteScopedValidationDuration)
	defer cancel()
	native := &routeNativeRuleContext{validation: validation, resolution: resolution, metadata: metadata, original: m.original,
		target: metadata.RouteTargetIdentity(), port: metadata.DstPort, network: C.UDP}
	native.active.Store(true)
	defer native.active.Store(false)
	resolution.nativeRuleContext = native
	inspect(resolution)
}
