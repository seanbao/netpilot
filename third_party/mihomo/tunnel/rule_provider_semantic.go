package tunnel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	R "github.com/metacubex/mihomo/rules"
)

// This is a stable description, never permission or a publication token. The
// normal catalog token still fences the actual provider snapshot before/after.
// An unknown provider/strategy leaves it empty without changing ordinary rules.
func routeAuthorityRuleProviderSemantic(rule C.Rule, names []string, providers map[string]P.RuleProvider, inspector *R.RouteNativeRuleInspector, memo map[C.Rule]string) string {
	if len(names) == 0 {
		return ""
	}
	shape := routeAuthorityProviderRuleShape(rule, inspector, memo, make(map[C.Rule]bool), 0)
	if !routeNativeHash(shape) {
		return ""
	}
	h := sha256.New()
	_, _ = h.Write([]byte("netpilot-rule-provider-semantic-v1\x00" + shape))
	for _, name := range names {
		provider := providers[name]
		if !routeNativeConcrete(provider, "github.com/metacubex/mihomo/rules/provider", "RuleSetProvider", "InlineProvider") || !authorityTracked(provider) {
			return ""
		}
		reader, ok := provider.(P.RuleProviderContentIdentityReader)
		if !ok {
			return ""
		}
		content, generation := reader.RuleProviderContentIdentity()
		confirmed, currentGeneration := reader.RuleProviderContentIdentity()
		if !routeNativeHash(content) || content != confirmed || generation != currentGeneration {
			return ""
		}
		if inspector.ConsumeWork(len(name)+len(content)) != nil {
			return ""
		}
		_, _ = fmt.Fprintf(h, "%d:%s%s", len(name), name, content)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// The strict inspector already hashes exact built-in predicate options and
// ordered logical children. SUB-RULE additionally depends on its actual table;
// include every referenced row, not only a same-name output/provider list.
func routeAuthorityProviderRuleShape(rule C.Rule, inspector *R.RouteNativeRuleInspector, memo map[C.Rule]string, active map[C.Rule]bool, depth int) string {
	if depth > 64 || rule == nil || active[rule] {
		return ""
	}
	if value, found := memo[rule]; found {
		return value
	}
	descriptor, err := inspector.InspectAtDepth(rule, depth)
	if err != nil || !routeNativeHash(descriptor.SemanticSHA256) {
		return ""
	}
	active[rule] = true
	defer delete(active, rule)
	h := sha256.New()
	_, _ = h.Write([]byte("netpilot-rule-provider-shape-v1\x00" + descriptor.SemanticSHA256))
	for _, child := range descriptor.ReferencedRules {
		value := routeAuthorityProviderRuleShape(child, inspector, memo, active, depth+1)
		if !routeNativeHash(value) || inspector.ConsumeWork(len(value)) != nil {
			return ""
		}
		_, _ = h.Write([]byte(value))
	}
	value := "sha256:" + hex.EncodeToString(h.Sum(nil))
	memo[rule] = value
	return value
}
