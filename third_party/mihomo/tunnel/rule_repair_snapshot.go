package tunnel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"sort"

	C "github.com/metacubex/mihomo/constant"
)

var ErrRuleRepairSnapshot = errors.New("installed rule inspection is unavailable or changed")

type InspectedRouteRule struct {
	// Index is the real zero-based position in the installed top-level array.
	// It is not a YAML line number or a claim about a historical flow's index.
	Index              int              `json:"index"`
	Fingerprint        string           `json:"fingerprint"`
	OriginalAdapter    string           `json:"original_adapter"`
	AdapterDisposition string           `json:"adapter_disposition"`
	SupportsUDP        bool             `json:"supports_udp"`
	SupportsUDPKnown   bool             `json:"supports_udp_known"`
	AdapterKind        string           `json:"adapter_kind"`
	AdapterIsGroup     bool             `json:"adapter_is_group"`
	Inspection         C.RuleInspection `json:"inspection"`
}

type RuleRepairSnapshot struct {
	Revision       string                     `json:"revision"`
	Mode           string                     `json:"mode"`
	Rules          []InspectedRouteRule       `json:"rules"`
	Providers      []C.RuleProviderInspection `json:"providers"`
	ruleRefs       []C.Rule
	providerRefs   map[string]any
	providerTokens map[string]any
}

func sameInspectionToken(a, b any) bool { return a == nil && b == nil || comparableSame(a, b) }

func providerInspectionToken(p any) any {
	if inspected, ok := p.(C.RuleProviderInspectable); ok {
		return inspected.InspectionGeneration()
	}
	if provider, ok := p.(interface{ Strategy() any }); ok {
		return provider.Strategy()
	}
	return nil
}

// Current also checks retained native object identities. Opaque definitions
// cannot be rebound just because their diagnostic display strings are equal.
func (s RuleRepairSnapshot) Current() bool {
	configMux.RLock()
	defer configMux.RUnlock()
	if s.Mode != mode.Load().String() || len(s.ruleRefs) != len(rules) || len(s.providerRefs) != len(ruleProviders) {
		return false
	}
	for i, r := range rules {
		if !comparableSame(r, s.ruleRefs[i]) {
			return false
		}
		if w, ok := r.(C.RuleWrapper); ok && w.IsDisabled() != s.Rules[i].Inspection.Disabled {
			return false
		}
	}
	for name, p := range ruleProviders {
		if !sameInspectionToken(p, s.providerRefs[name]) || p != nil && !sameInspectionToken(providerInspectionToken(p), s.providerTokens[name]) {
			return false
		}
	}
	return true
}

// CaptureRuleRepairSnapshot never matches, resolves, dials, reads files or
// changes rules. It captures one config array and immutable provider strategies.
// Revision covers this observed installed definition/content view; opaque
// external geodata/inbound predicates remain unknown to its consumer.
func CaptureRuleRepairSnapshot() (RuleRepairSnapshot, error) {
	configMux.RLock()
	currentMode := mode.Load()
	originals := append([]C.Rule(nil), rules...)
	ps, rps := maps.Clone(proxies), maps.Clone(ruleProviders)
	configMux.RUnlock()
	if len(originals) == 0 || len(originals) > 4096 || len(rps) > 256 {
		return RuleRepairSnapshot{}, ErrRuleRepairSnapshot
	}
	out := RuleRepairSnapshot{Mode: currentMode.String(), ruleRefs: originals, providerRefs: map[string]any{}}
	providerTokens := map[string]any{}
	providerBudget := 8192
	names := make([]string, 0, len(rps))
	for name := range rps {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		provider := rps[name]
		out.providerRefs[name] = provider
		if provider == nil {
			out.Providers = append(out.Providers, C.RuleProviderInspection{Name: name, UnknownReason: "provider_unavailable"})
			continue
		}
		providerTokens[name] = providerInspectionToken(provider)
		if inspected, ok := provider.(C.RuleProviderInspectable); ok {
			if providerBudget <= 0 {
				out.Providers = append(out.Providers, C.RuleProviderInspection{Name: name, Behavior: provider.Behavior().String(), UnknownReason: "snapshot_provider_budget"})
				continue
			}
			limit := providerBudget
			if limit > 4096 {
				limit = 4096
			}
			view := inspected.InspectRules(limit)
			providerBudget -= len(view.Rules)
			if !sameInspectionToken(providerTokens[name], view.Generation) || !sameInspectionToken(providerTokens[name], providerInspectionToken(provider)) {
				return RuleRepairSnapshot{}, ErrRuleRepairSnapshot
			}
			view.Name = name
			out.Providers = append(out.Providers, view)
		} else {
			out.Providers = append(out.Providers, C.RuleProviderInspection{Name: name, Behavior: provider.Behavior().String(), UnknownReason: "provider_inspection_unsupported"})
		}
	}
	budget := 16384
	for index, rule := range originals {
		if rule == nil || budget <= 0 {
			return RuleRepairSnapshot{}, ErrRuleRepairSnapshot
		}
		view := C.InspectRule(rule, &budget, 0)
		adapter, disposition := rule.Adapter(), "route"
		supportsUDP := false
		udpKnown, isGroup, adapterKind := false, false, ""
		if proxy := ps[adapter]; proxy == nil {
			disposition = "missing"
		} else {
			adapter = proxy.Name()
			adapterKind = proxy.Type().String()
			switch proxy.Type() {
			case C.Reject, C.RejectDrop:
				disposition = "reject"
			case C.Pass, C.PassRule, C.Rematch, C.Dns:
				disposition = "managed"
			case C.Relay, C.Selector, C.Fallback, C.URLTest, C.LoadBalance:
				// A normal proxy group is a route, not an administrator policy.
				// Its predicate/group name are known; its selected node is not.
				isGroup = true
			}
			if !isGroup {
				supportsUDP = proxy.SupportUDP()
				udpKnown = true
			}
		}
		kind := RouteResolutionConcreteRule
		if rule.RuleType() == C.MATCH {
			kind = RouteResolutionProfileFallback
		}
		fingerprint := routeResolutionFingerprint(string(kind), currentMode.String(), rule.RuleType().String(), rule.Payload(), rule.Adapter(), adapter, "")
		out.Rules = append(out.Rules, InspectedRouteRule{Index: index, Fingerprint: fingerprint, OriginalAdapter: adapter, AdapterDisposition: disposition, SupportsUDP: supportsUDP, SupportsUDPKnown: udpKnown, AdapterKind: adapterKind, AdapterIsGroup: isGroup, Inspection: view})
	}
	configMux.RLock()
	defer configMux.RUnlock()
	if mode.Load() != currentMode || len(rules) != len(originals) || len(ruleProviders) != len(rps) {
		return RuleRepairSnapshot{}, ErrRuleRepairSnapshot
	}
	for i, rule := range rules {
		if !comparableSame(rule, originals[i]) {
			return RuleRepairSnapshot{}, ErrRuleRepairSnapshot
		}
		if wrapper, ok := rule.(C.RuleWrapper); ok && wrapper.IsDisabled() != out.Rules[i].Inspection.Disabled {
			return RuleRepairSnapshot{}, ErrRuleRepairSnapshot
		}
	}
	for name, p := range rps {
		if !sameInspectionToken(p, ruleProviders[name]) || p != nil && !sameInspectionToken(providerTokens[name], providerInspectionToken(p)) {
			return RuleRepairSnapshot{}, ErrRuleRepairSnapshot
		}
	}
	for name, p := range ps {
		if !comparableSame(p, proxies[name]) {
			return RuleRepairSnapshot{}, ErrRuleRepairSnapshot
		}
	}
	bytes, err := json.Marshal(out)
	if err != nil {
		return RuleRepairSnapshot{}, err
	}
	digest := sha256.Sum256(bytes)
	out.Revision = "sha256:" + hex.EncodeToString(digest[:])
	out.providerTokens = providerTokens
	return out, nil
}
