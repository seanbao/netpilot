package provider

import C "github.com/metacubex/mihomo/constant"

// RouteNativeInspection is metadata only: no getProvider, payload loading,
// inspection of provider rules, source/destination swap or DNS callback.
func (r *RuleSet) RouteNativeInspection() C.RouteNativeRuleInspection {
	return C.RouteNativeRuleInspection{Kind: C.RuleSet, Value: r.ruleProviderName,
		Adapter: r.adapter, ProviderNames: []string{r.ruleProviderName}, SourceIP: r.isSrc, NoResolveIP: r.noResolveIP}
}
